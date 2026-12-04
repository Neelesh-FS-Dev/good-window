package service

import (
	"math"
	"time"

	"goodwind/api/internal/model"
	"goodwind/api/internal/scoring"
)

// Horizon is the number of hours on the timeline (docs/SCORING.md §9).
const Horizon = 48

// HourResult is one scored hour with everything needed to explain it.
type HourResult struct {
	Time       time.Time
	Score      *int
	Rating     *scoring.Rating
	Partial    bool
	Reasons    []scoring.Reason
	Factors    scoring.Factors
	HasFactors bool
	Inputs     model.HourForecast
	AQI        *float64
	Limiting   []string
}

// BuildTimeline scores the 48 hours that start at now's hour, in loc. It is pure:
// the same inputs always give the same output. The worker and the API both use it.
func BuildTimeline(fc model.Forecast, aq *model.AirQuality, act scoring.Activity, tol scoring.Tolerance,
	now time.Time, loc *time.Location) ([]HourResult, error) {

	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, loc)
	end := start.Add(Horizon * time.Hour)

	aqByHour := map[int64]*float64{}
	if aq != nil {
		for _, h := range aq.Hours {
			aqByHour[h.Time.Unix()] = h.EAQI
		}
	}

	out := make([]HourResult, 0, Horizon)
	for _, h := range fc.Hours {
		if h.Time.Before(start) || !h.Time.Before(end) {
			continue
		}
		aqi := aqByHour[h.Time.Unix()]
		in := scoring.Input{
			ApparentC:     h.ApparentC,
			PrecipProbPct: h.PrecipProbPct,
			PrecipMM:      h.PrecipMM,
			WindKmh:       h.WindKmh,
			GustKmh:       h.GustKmh,
			UVIndex:       h.UVIndex,
			WeatherCode:   h.WeatherCode,
			IsDay:         h.IsDay,
			AQIEU:         aqi,
		}
		if h.Missing {
			// Missing hours go through the same path as any NaN input: score nil, data_missing.
			in.ApparentC, in.PrecipProbPct, in.PrecipMM = math.NaN(), math.NaN(), math.NaN()
			in.WindKmh, in.GustKmh, in.UVIndex = math.NaN(), math.NaN(), math.NaN()
		}
		res, err := scoring.Score(in, act, tol)
		if err != nil {
			return nil, err
		}
		hr := HourResult{
			Time:       h.Time,
			Score:      res.Score,
			Rating:     res.Rating,
			Partial:    res.Partial,
			Reasons:    res.Reasons,
			Factors:    res.Factors,
			HasFactors: res.Score != nil,
			Inputs:     h,
			AQI:        aqi,
			Limiting:   res.Limiting,
		}
		out = append(out, hr)
	}
	return out, nil
}

// ScoredHours converts the timeline for the scoring window functions.
func ScoredHours(tl []HourResult) []scoring.Hour {
	out := make([]scoring.Hour, len(tl))
	for i, h := range tl {
		out[i] = scoring.Hour{Start: h.Time, Score: h.Score}
	}
	return out
}
