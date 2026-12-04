package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/cache"
	"goodwind/api/internal/domain"
	"goodwind/api/internal/model"
	"goodwind/api/internal/scoring"
)

// SourceInfo is the attribution and freshness shown with every score.
type SourceInfo struct {
	ForecastProvider  string
	ForecastFetchedAt time.Time
	AirProvider       string
	AirFetchedAt      *time.Time
	Attribution       []string
	Stale             bool
}

// ForecastView is the 48-hour result for one location and activity.
type ForecastView struct {
	Location       domain.Location
	Activity       domain.Activity
	GeneratedAt    time.Time
	ScoringVersion string
	Source         SourceInfo
	Windows        []scoring.Window
	Best           *scoring.Window
	Summary        string
	Hours          []HourResult
}

// Forecast returns the scored timeline for a saved place and activity.
func (s *Service) Forecast(ctx context.Context, userID, locID uuid.UUID, act domain.Activity) (ForecastView, error) {
	if !validActivity(act) {
		return ForecastView{}, &ValidationError{Fields: []FieldError{{Field: "activity", Message: "unknown activity"}}}
	}
	loc, err := s.GetLocation(ctx, userID, locID)
	if err != nil {
		return ForecastView{}, err
	}
	tol, err := s.toleranceFor(ctx, userID, act)
	if err != nil {
		return ForecastView{}, err
	}
	now := s.now()
	if err := s.d.Store.Repo().TouchLocation(ctx, loc.ID, now); err != nil {
		s.d.Log.Warn("touch location failed", "err", err)
	}

	fc, aq, fcStale, aqStale, err := s.loadWeather(ctx, loc.Latitude, loc.Longitude)
	if err != nil {
		return ForecastView{}, err
	}

	tz := locationZone(loc, s.d.Log)
	tl, err := BuildTimeline(fc.Value, aq.value(), scoring.Activity(act), scoring.Tolerance(tol), now, tz)
	if err != nil {
		return ForecastView{}, err
	}
	windows := scoring.Windows(ScoredHours(tl), scoring.GoodThreshold, 1)
	best, ok := scoring.Best(windows)

	view := ForecastView{
		Location:       loc,
		Activity:       act,
		GeneratedAt:    now.UTC(),
		ScoringVersion: scoring.Version,
		Source:         sourceInfo(fc, aq, fcStale || aqStale),
		Windows:        windows,
		Summary:        scoring.Summary(scoring.Activity(act), best, ok),
		Hours:          tl,
	}
	if ok {
		view.Best = &best
	}
	return view, nil
}

// weatherEnvelope pairs an envelope with its value's presence.
type weatherEnvelope struct {
	cache.Envelope[model.AirQuality]
	ok bool
}

func (w weatherEnvelope) value() *model.AirQuality {
	if !w.ok {
		return nil
	}
	v := w.Value
	return &v
}

// loadWeather fetches the forecast (required) and air quality (optional) in parallel.
// Air-quality failure is not fatal: the scores are marked partial instead.
func (s *Service) loadWeather(ctx context.Context, lat, lon float64) (
	cache.Envelope[model.Forecast], weatherEnvelope, bool, bool, error) {

	var (
		fc      cache.Envelope[model.Forecast]
		fcStale bool
		fcErr   error
		aq      weatherEnvelope
		aqStale bool
		aqErr   error
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		fc, fcStale, fcErr = s.d.Cache.Forecast(ctx, lat, lon)
	}()
	go func() {
		defer wg.Done()
		var env cache.Envelope[model.AirQuality]
		env, aqStale, aqErr = s.d.Cache.AirQuality(ctx, lat, lon)
		aq = weatherEnvelope{Envelope: env, ok: aqErr == nil}
	}()
	wg.Wait()

	if fcErr != nil {
		s.d.Log.Warn("forecast unavailable", "err", fcErr)
		return fc, weatherEnvelope{}, false, false, ErrProviderUnavailable
	}
	if aqErr != nil {
		s.d.Log.Warn("air quality unavailable; scoring without AQI", "err", aqErr)
	}
	return fc, aq, fcStale, aqStale, nil
}

func sourceInfo(fc cache.Envelope[model.Forecast], aq weatherEnvelope, stale bool) SourceInfo {
	info := SourceInfo{
		ForecastProvider:  fc.Value.Provider,
		ForecastFetchedAt: fc.FetchedAt,
		Attribution:       []string{Sources[0].Attribution},
		Stale:             stale,
	}
	if aq.ok {
		t := aq.FetchedAt
		info.AirProvider = aq.Value.Provider
		info.AirFetchedAt = &t
		info.Attribution = append(info.Attribution, Sources[1].Attribution)
	}
	return info
}

func locationZone(loc domain.Location, log interface{ Warn(string, ...any) }) *time.Location {
	tz, err := time.LoadLocation(loc.Timezone)
	if err != nil {
		log.Warn("bad stored timezone; using UTC", "location_id", loc.ID, "timezone", loc.Timezone)
		return time.UTC
	}
	return tz
}

func validActivity(a domain.Activity) bool {
	switch a {
	case domain.ActivityWalk, domain.ActivityRun, domain.ActivityCycle, domain.ActivityDining:
		return true
	}
	return false
}

// ValidActivity is exported for the handler layer.
func ValidActivity(a domain.Activity) bool { return validActivity(a) }

// PreviewOutcome is the summary for one setting.
type PreviewOutcome struct {
	Best      *scoring.Window
	GoodHours int
}

// PreviewRow compares the saved setting with a proposed one for one activity.
type PreviewRow struct {
	Activity domain.Activity
	Before   PreviewOutcome
	After    PreviewOutcome
}

// Preview shows how proposed activity settings would change the best window.
// Nothing is saved. Cached weather is used, so a warm cache makes no provider calls.
func (s *Service) Preview(ctx context.Context, userID, locID uuid.UUID, proposed []domain.ActivitySetting) ([]PreviewRow, error) {
	for _, p := range proposed {
		if !validActivity(p.Activity) {
			return nil, &ValidationError{Fields: []FieldError{{Field: "activities", Message: "unknown activity"}}}
		}
	}
	loc, err := s.GetLocation(ctx, userID, locID)
	if err != nil {
		return nil, err
	}
	saved, err := s.GetActivities(ctx, userID)
	if err != nil {
		return nil, err
	}
	savedTol := map[domain.Activity]domain.Tolerance{}
	for _, it := range saved {
		savedTol[it.Activity] = it.Tolerance
	}
	fc, aq, _, _, err := s.loadWeather(ctx, loc.Latitude, loc.Longitude)
	if err != nil {
		return nil, err
	}
	now := s.now()
	tz := locationZone(loc, s.d.Log)
	outcome := func(act domain.Activity, tol domain.Tolerance) (PreviewOutcome, error) {
		tl, err := BuildTimeline(fc.Value, aq.value(), scoring.Activity(act), scoring.Tolerance(tol), now, tz)
		if err != nil {
			return PreviewOutcome{}, err
		}
		scored := ScoredHours(tl)
		var good int
		for _, h := range tl {
			if h.Score != nil && *h.Score >= scoring.GoodThreshold {
				good++
			}
		}
		best, ok := scoring.Best(scoring.Windows(scored, scoring.GoodThreshold, 1))
		out := PreviewOutcome{GoodHours: good}
		if ok {
			out.Best = &best
		}
		return out, nil
	}

	rows := make([]PreviewRow, 0, len(proposed))
	for _, p := range proposed {
		before, err := outcome(p.Activity, savedTolOrDefault(savedTol, p.Activity))
		if err != nil {
			return nil, err
		}
		after, err := outcome(p.Activity, p.Tolerance)
		if err != nil {
			return nil, err
		}
		rows = append(rows, PreviewRow{Activity: p.Activity, Before: before, After: after})
	}
	return rows, nil
}

func savedTolOrDefault(m map[domain.Activity]domain.Tolerance, a domain.Activity) domain.Tolerance {
	if t, ok := m[a]; ok {
		return t
	}
	return domain.ToleranceStandard
}
