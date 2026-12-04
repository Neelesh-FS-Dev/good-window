// Package worker refreshes forecasts for active places and evaluates alert rules.
// Rules: docs/SCORING.md §10 and docs/adr/0005-alert-dedupe-and-rate-limit.md.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"goodwind/api/internal/cache"
	"goodwind/api/internal/domain"
	"goodwind/api/internal/model"
	"goodwind/api/internal/observability"
	"goodwind/api/internal/push"
	"goodwind/api/internal/ratelimit"
	"goodwind/api/internal/scoring"
	"goodwind/api/internal/service"
	"goodwind/api/internal/store"
)

// Policy constants from SCORING.md §10 and ADR-0005.
const (
	AlertLookahead     = 24 * time.Hour
	DedupeLookback     = 48 * time.Hour
	DailyPushCap       = 4
	PushCounterTTL     = 25 * time.Hour
	ActiveViewedWindow = 24 * time.Hour
	RefreshConcurrency = 8
	TokenRetention     = 30 * 24 * time.Hour
	leaderKey          = "worker:leader"
)

// DeviceSender delivers to one registered device. push.Router implements it.
type DeviceSender interface {
	Send(ctx context.Context, d domain.Device, msg push.Message) error
}

// Deps are the worker's collaborators.
type Deps struct {
	Store      *store.Store
	Cache      *cache.Cache
	Push       DeviceSender
	Limiter    *ratelimit.Limiter
	Redis      *redis.Client
	Metrics    *observability.Metrics // may be nil
	Log        *slog.Logger
	Clock      func() time.Time
	InstanceID string
	Tick       time.Duration
}

// Worker runs the scheduler.
type Worker struct {
	d Deps
}

// New builds a worker.
func New(d Deps) *Worker {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Tick <= 0 {
		d.Tick = 15 * time.Minute
	}
	if d.InstanceID == "" {
		d.InstanceID = uuid.NewString()
	}
	return &Worker{d: d}
}

// Report summarizes one run.
type Report struct {
	Locations     int
	Subscriptions int
	Sent          int
	Failures      int
	Invalidated   int
	Suppressed    map[string]int // quiet_hours, duplicate, rate_limited, no_device
	TokensPruned  int64
}

// Run ticks until ctx is done. It runs once immediately so a restart does not wait a full interval.
func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.d.Tick)
	defer ticker.Stop()
	for {
		if _, _, err := w.Tick(ctx); err != nil && ctx.Err() == nil {
			w.d.Log.Error("worker run failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// Tick runs one cycle if this instance holds the leader lock. ran is false otherwise.
func (w *Worker) Tick(ctx context.Context) (rep Report, ran bool, err error) {
	ok, err := w.leadership(ctx)
	if err != nil {
		return Report{}, false, err
	}
	if !ok {
		return Report{}, false, nil
	}
	rep, err = w.RunOnce(ctx)
	return rep, true, err
}

// leadership takes or renews the leader lock. The lock lasts two ticks, so a crashed leader is replaced.
func (w *Worker) leadership(ctx context.Context) (bool, error) {
	ttl := 2 * w.d.Tick
	got, err := w.d.Redis.SetNX(ctx, leaderKey, w.d.InstanceID, ttl).Result()
	if err != nil {
		return false, err
	}
	if got {
		return true, nil
	}
	cur, err := w.d.Redis.Get(ctx, leaderKey).Result()
	if err != nil {
		return false, nil // lock expired between calls; try again next tick
	}
	if cur != w.d.InstanceID {
		return false, nil
	}
	return true, w.d.Redis.Expire(ctx, leaderKey, ttl).Err()
}

// RunOnce refreshes active locations, evaluates every enabled alert, and prunes old tokens.
// It does not check leadership; Tick does.
func (w *Worker) RunOnce(ctx context.Context) (Report, error) {
	now := w.d.Clock()
	rep := Report{Suppressed: map[string]int{}}

	locs, err := w.d.Store.Repo().ActiveLocations(ctx, now.Add(-ActiveViewedWindow))
	if err != nil {
		return rep, fmt.Errorf("active locations: %w", err)
	}
	rep.Locations = len(locs)
	w.refreshLocations(ctx, locs, &rep)

	subs, err := w.d.Store.Repo().ListEnabledAlerts(ctx)
	if err != nil {
		return rep, fmt.Errorf("list alerts: %w", err)
	}
	rep.Subscriptions = len(subs)
	byID := make(map[uuid.UUID]domain.Location, len(locs))
	for _, l := range locs {
		byID[l.ID] = l
	}
	ev := newEvaluator(w, now, &rep)
	for _, sub := range subs {
		loc, ok := byID[sub.LocationID]
		if !ok {
			continue
		}
		if err := ev.evaluate(ctx, sub, loc); err != nil {
			rep.Failures++
			w.d.Log.Warn("alert evaluation failed", "subscription_id", sub.ID, "err", err)
		}
	}

	n, err := w.d.Store.Repo().PruneRefreshTokens(ctx, now.Add(-TokenRetention))
	if err != nil {
		w.d.Log.Warn("prune refresh tokens failed", "err", err)
	}
	rep.TokensPruned = n
	w.d.Log.Info("worker run",
		"locations", rep.Locations, "subscriptions", rep.Subscriptions, "sent", rep.Sent,
		"failures", rep.Failures, "invalidated", rep.Invalidated, "suppressed", rep.Suppressed)
	return rep, nil
}

// refreshLocations reads each active place's forecast and air quality. Cache reads refresh
// stale entries in the background and fetch misses, so each place costs at most one provider call per TTL.
func (w *Worker) refreshLocations(ctx context.Context, locs []domain.Location, rep *Report) {
	seen := map[string]bool{}
	var keys []domain.Location
	for _, l := range locs {
		k := cache.Key("fc", l.Latitude, l.Longitude)
		if !seen[k] {
			seen[k] = true
			keys = append(keys, l)
		}
	}
	sem := make(chan struct{}, RefreshConcurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, l := range keys {
		wg.Add(1)
		sem <- struct{}{}
		go func(l domain.Location) {
			defer wg.Done()
			defer func() { <-sem }()
			_, _, errFC := w.d.Cache.Forecast(ctx, l.Latitude, l.Longitude)
			_, _, errAQ := w.d.Cache.AirQuality(ctx, l.Latitude, l.Longitude)
			if errFC != nil {
				mu.Lock()
				rep.Failures++
				mu.Unlock()
				w.d.Log.Warn("forecast refresh failed", "err", errFC)
			}
			if errAQ != nil {
				w.d.Log.Warn("air quality refresh failed", "err", errAQ)
			}
		}(l)
	}
	wg.Wait()
}

// evaluator caches per-user context for one run.
type evaluator struct {
	w     *Worker
	now   time.Time
	rep   *Report
	prefs map[uuid.UUID]userContext
}

type userContext struct {
	loc        *time.Location
	quiet      domain.QuietHours
	tolerances map[domain.Activity]domain.Tolerance
	devices    []domain.Device
}

func newEvaluator(w *Worker, now time.Time, rep *Report) *evaluator {
	return &evaluator{w: w, now: now, rep: rep, prefs: map[uuid.UUID]userContext{}}
}

func (e *evaluator) userCtx(ctx context.Context, userID uuid.UUID) (userContext, error) {
	if c, ok := e.prefs[userID]; ok {
		return c, nil
	}
	r := e.w.d.Store.Repo()
	p, found, err := r.GetPreferences(ctx, userID)
	if err != nil {
		return userContext{}, err
	}
	if !found {
		p = domain.DefaultPreferences("UTC")
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	acts, err := r.ListActivities(ctx, userID)
	if err != nil {
		return userContext{}, err
	}
	tol := map[domain.Activity]domain.Tolerance{}
	for _, a := range domain.DefaultActivities() {
		tol[a.Activity] = a.Tolerance
	}
	for _, a := range acts {
		tol[a.Activity] = a.Tolerance
	}
	devices, err := r.ListDevices(ctx, userID)
	if err != nil {
		return userContext{}, err
	}
	c := userContext{loc: loc, quiet: p.QuietHours, tolerances: tol, devices: devices}
	e.prefs[userID] = c
	return c, nil
}

// evaluate applies the alert rule to one subscription and notifies each new qualifying window.
func (e *evaluator) evaluate(ctx context.Context, sub domain.AlertSubscription, loc domain.Location) error {
	uc, err := e.userCtx(ctx, sub.UserID)
	if err != nil {
		return err
	}
	fc, _, err := e.w.d.Cache.Forecast(ctx, loc.Latitude, loc.Longitude)
	if err != nil {
		return fmt.Errorf("forecast: %w", err)
	}
	var aq *model.AirQuality
	if env, _, err := e.w.d.Cache.AirQuality(ctx, loc.Latitude, loc.Longitude); err == nil {
		v := env.Value
		aq = &v
	}
	locZone, err := time.LoadLocation(loc.Timezone)
	if err != nil {
		locZone = time.UTC
	}
	tl, err := service.BuildTimeline(fc.Value, aq, scoring.Activity(sub.Activity),
		scoring.Tolerance(uc.tolerances[sub.Activity]), e.now, locZone)
	if err != nil {
		return err
	}
	windows := scoring.Windows(service.ScoredHours(tl), sub.MinScore, sub.MinHours)
	for _, win := range windows {
		if !win.End.After(e.now) || win.Start.After(e.now.Add(AlertLookahead)) {
			continue
		}
		if err := e.notify(ctx, sub, loc, uc, win); err != nil {
			return err
		}
	}
	return nil
}

// notify runs the gates in order: quiet hours, dedupe, daily cap, devices, then send.
// The window is recorded only after at least one device accepts the push.
func (e *evaluator) notify(ctx context.Context, sub domain.AlertSubscription, loc domain.Location,
	uc userContext, win scoring.Window) error {

	r := e.w.d.Store.Repo()
	if uc.quiet.Enabled && InQuietHours(e.now, uc.loc, uc.quiet.Start, uc.quiet.End) {
		e.suppress("quiet_hours")
		return nil
	}
	dup, err := r.HasOverlappingDelivery(ctx, sub.ID, win.Start, win.End, e.now.Add(-DedupeLookback))
	if err != nil {
		return err
	}
	if dup {
		e.suppress("duplicate")
		return nil
	}
	key := pushKey(sub.UserID, e.now)
	count, err := e.w.d.Limiter.Count(ctx, key)
	if err != nil {
		return err
	}
	if count >= DailyPushCap {
		e.suppress("rate_limited")
		return nil
	}
	if len(uc.devices) == 0 {
		e.suppress("no_device")
		return nil
	}

	msg := push.Message{
		Title: fmt.Sprintf("Good window at %s", loc.Label),
		Body: fmt.Sprintf("Good time to %s: %s (%s).",
			scoring.ActivityVerb(scoring.Activity(sub.Activity)),
			scoring.FormatRange(win.Start.In(uc.loc), win.End.In(uc.loc)), win.Rating),
		Data: map[string]string{
			"location_id":  loc.ID.String(),
			"activity":     string(sub.Activity),
			"window_start": win.Start.UTC().Format(time.RFC3339),
		},
	}
	sentTo := 0
	for _, d := range uc.devices {
		err := e.w.d.Push.Send(ctx, d, msg)
		switch {
		case err == nil:
			sentTo++
			e.metric(string(d.Platform), "sent")
		case errors.Is(err, push.ErrInvalidToken):
			e.metric(string(d.Platform), "invalid_token")
			e.rep.Invalidated++
			if derr := r.DeleteDeviceByToken(ctx, d.PushToken); derr != nil {
				e.w.d.Log.Warn("remove invalid device failed", "err", derr)
			}
		default:
			e.metric(string(d.Platform), "error")
			e.rep.Failures++
			e.w.d.Log.Warn("push failed", "platform", d.Platform, "err", err)
		}
	}
	if sentTo == 0 {
		return nil // nothing accepted; the next run retries
	}
	if _, err := r.InsertDelivery(ctx, sub.ID, win.Start, win.End, win.MeanScore, scoring.Version); err != nil {
		return err
	}
	if err := e.w.d.Limiter.Add(ctx, key, PushCounterTTL); err != nil {
		e.w.d.Log.Warn("push counter update failed", "err", err)
	}
	e.rep.Sent++
	return nil
}

func (e *evaluator) suppress(reason string) {
	e.rep.Suppressed[reason]++
	if e.w.d.Metrics != nil {
		e.w.d.Metrics.AlertsSuppressed.WithLabelValues(reason).Inc()
	}
}

func (e *evaluator) metric(platform, result string) {
	if e.w.d.Metrics != nil {
		e.w.d.Metrics.PushDeliveries.WithLabelValues(platform, result).Inc()
	}
}

func pushKey(userID uuid.UUID, now time.Time) string {
	return fmt.Sprintf("push:%s:%s", userID, now.UTC().Format("20060102"))
}
