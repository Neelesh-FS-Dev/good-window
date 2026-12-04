package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/cache"
	"goodwind/api/internal/domain"
	"goodwind/api/internal/model"
	"goodwind/api/internal/provider/mock"
	"goodwind/api/internal/push"
	"goodwind/api/internal/ratelimit"
	"goodwind/api/internal/store"
	"goodwind/api/internal/testutil"
)

var (
	ist    = time.FixedZone("IST", 5*3600+1800)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))
)

// fakeDevices records pushes and can be told to fail with a given error.
type fakeDevices struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (f *fakeDevices) Send(_ context.Context, _ domain.Device, _ push.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.err
}

func (f *fakeDevices) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// rainyThenGood returns 72 hours from the start hour. Hours 0–1 and 8 onward are
// rainy; hours 2–7 are calm. That yields one six-hour good window starting at hour 2.
func rainyThenGood(start time.Time) model.Forecast {
	fc := mock.Hours(start)
	for i := range fc.Hours {
		if i < 2 || i >= 8 {
			fc.Hours[i].PrecipProbPct = 85
			fc.Hours[i].PrecipMM = 1.4
		}
	}
	return fc
}

type rig struct {
	store *store.Store
	dev   *fakeDevices
	w     *Worker
	clock *time.Time
	mu    sync.Mutex
}

// newRig wires a worker to real PostgreSQL and in-memory Redis.
func newRig(t *testing.T, now time.Time, dev *fakeDevices) *rig {
	t.Helper()
	s := testutil.Store(t)
	rdb, _ := testutil.Redis(t)
	fc := &mock.Forecast{Fn: func(_ context.Context, _, _ float64) (model.Forecast, error) {
		return rainyThenGood(now), nil
	}}
	aq := &mock.AirQuality{}
	r := &rig{store: s, dev: dev, clock: &now}
	c := cache.New(rdb, fc, aq, cache.DefaultOptions(), nil, logger)
	r.w = New(Deps{
		Store: s, Cache: c, Push: dev, Limiter: ratelimit.New(rdb, logger), Redis: rdb,
		Log: logger, InstanceID: "test-leader", Tick: 15 * time.Minute,
		Clock: func() time.Time {
			r.mu.Lock()
			defer r.mu.Unlock()
			return *r.clock
		},
	})
	return r
}

func (r *rig) advance(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	*r.clock = r.clock.Add(d)
}

// seedUser creates a user with preferences, one place, an alert on that place, and a device.
func seedUser(t *testing.T, s *store.Store, quiet *domain.QuietHours) (domain.User, domain.Location, domain.AlertSubscription) {
	t.Helper()
	ctx := context.Background()
	repo := s.Repo()
	u, err := repo.CreateUser(ctx, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	p := domain.DefaultPreferences("Asia/Kolkata")
	if quiet != nil {
		p.QuietHours = *quiet
	}
	if err := repo.UpsertPreferences(ctx, u.ID, p); err != nil {
		t.Fatal(err)
	}
	loc, err := repo.InsertLocation(ctx, domain.Location{
		ID: uuid.New(), UserID: u.ID, Label: "Home", Latitude: 18.52, Longitude: 73.86, Timezone: "Asia/Kolkata",
	})
	if err != nil {
		t.Fatal(err)
	}
	alert, err := repo.InsertAlert(ctx, domain.AlertSubscription{
		ID: uuid.New(), UserID: u.ID, LocationID: loc.ID, Activity: domain.ActivityWalk,
		MinScore: 60, MinHours: 2, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.UpsertDevice(ctx, u.ID, domain.PlatformIOS, "apns-token-0123456789"); err != nil {
		t.Fatal(err)
	}
	return u, loc, alert
}

// TestOneAlertPerWindow is the acceptance check: a user with two saved places gets one
// alert for the good window and no duplicates on later runs.
func TestOneAlertPerWindow(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 20, 0, 0, ist) // hour floor 18:00 IST; good window starts 20:00
	dev := &fakeDevices{}
	r := newRig(t, now, dev)
	ctx := context.Background()

	u, home, _ := seedUser(t, r.store, nil)
	// A second place with no alert must never be notified.
	if _, err := r.store.Repo().InsertLocation(ctx, domain.Location{
		ID: uuid.New(), UserID: u.ID, Label: "Work", Latitude: 19.07, Longitude: 72.87, Timezone: "Asia/Kolkata",
	}); err != nil {
		t.Fatal(err)
	}

	rep, ran, err := r.w.Tick(ctx)
	if err != nil || !ran {
		t.Fatalf("tick: ran=%v err=%v", ran, err)
	}
	if rep.Sent != 1 || dev.count() != 1 {
		t.Fatalf("first run: sent=%d pushes=%d, want 1 and 1 (report %+v)", rep.Sent, dev.count(), rep)
	}

	// Same window on later runs (15 min and 1 h later) must not notify again.
	r.advance(15 * time.Minute)
	rep, _, _ = r.w.Tick(ctx)
	if rep.Sent != 0 || rep.Suppressed["duplicate"] == 0 {
		t.Fatalf("second run should suppress as duplicate: %+v", rep)
	}
	r.advance(45 * time.Minute)
	rep, _, _ = r.w.Tick(ctx)
	if rep.Sent != 0 || dev.count() != 1 {
		t.Fatalf("third run: sent=%d pushes=%d, want 0 and 1", rep.Sent, dev.count())
	}

	// The window is recorded once.
	overlap, err := r.store.Repo().HasOverlappingDelivery(ctx,
		firstAlertID(t, r.store, u.ID), now.Add(2*time.Hour), now.Add(8*time.Hour), now.Add(-time.Hour))
	if err != nil || !overlap {
		t.Fatalf("delivery not recorded: overlap=%v err=%v", overlap, err)
	}
	_ = home
}

func firstAlertID(t *testing.T, s *store.Store, userID uuid.UUID) uuid.UUID {
	t.Helper()
	alerts, err := s.Repo().ListAlerts(context.Background(), userID)
	if err != nil || len(alerts) == 0 {
		t.Fatalf("list alerts: %v (%d)", err, len(alerts))
	}
	return alerts[0].ID
}

func TestQuietHoursSuppressWithoutRecording(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 20, 0, 0, ist)
	dev := &fakeDevices{}
	r := newRig(t, now, dev)
	// Quiet 17:00–19:00 covers now. The window is not recorded, so it can still fire later.
	seedUser(t, r.store, &domain.QuietHours{Enabled: true, Start: "17:00", End: "19:00"})

	rep, _, _ := r.w.Tick(context.Background())
	if rep.Sent != 0 || rep.Suppressed["quiet_hours"] != 1 || dev.count() != 0 {
		t.Fatalf("quiet hours: %+v pushes=%d", rep, dev.count())
	}

	// After quiet hours end, the same window is still upcoming and fires.
	r.advance(2 * time.Hour) // 20:20 IST, outside quiet hours
	rep, _, _ = r.w.Tick(context.Background())
	if rep.Sent != 1 {
		t.Fatalf("after quiet hours: sent=%d, want 1 (%+v)", rep.Sent, rep)
	}
}

func TestInvalidTokenRemovesDeviceAndRecordsNothing(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 20, 0, 0, ist)
	dev := &fakeDevices{err: push.ErrInvalidToken}
	r := newRig(t, now, dev)
	ctx := context.Background()
	u, _, _ := seedUser(t, r.store, nil)

	rep, _, _ := r.w.Tick(ctx)
	if rep.Invalidated != 1 || rep.Sent != 0 {
		t.Fatalf("invalid token: %+v", rep)
	}
	devices, _ := r.store.Repo().ListDevices(ctx, u.ID)
	if len(devices) != 0 {
		t.Fatal("invalid device was not removed")
	}
}

func TestTransientFailureRetriesNextRun(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 20, 0, 0, ist)
	dev := &fakeDevices{err: errors.Join(push.ErrTransient, errors.New("503"))}
	r := newRig(t, now, dev)
	seedUser(t, r.store, nil)
	ctx := context.Background()

	rep, _, _ := r.w.Tick(ctx)
	if rep.Sent != 0 || rep.Failures == 0 {
		t.Fatalf("transient: %+v", rep)
	}
	// The provider recovers. The window was not recorded, so the next run sends it.
	dev.mu.Lock()
	dev.err = nil
	dev.mu.Unlock()
	rep, _, _ = r.w.Tick(ctx)
	if rep.Sent != 1 {
		t.Fatalf("retry: sent=%d, want 1", rep.Sent)
	}
}

func TestOnlyOneLeaderRuns(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 20, 0, 0, ist)
	dev := &fakeDevices{}
	r := newRig(t, now, dev)
	seedUser(t, r.store, nil)

	other := New(Deps{
		Store: r.w.d.Store, Cache: r.w.d.Cache, Push: dev, Limiter: r.w.d.Limiter, Redis: r.w.d.Redis,
		Log: logger, InstanceID: "other", Tick: 15 * time.Minute, Clock: r.w.d.Clock,
	})
	ctx := context.Background()
	if _, ran, _ := r.w.Tick(ctx); !ran {
		t.Fatal("first instance should become leader")
	}
	if _, ran, _ := other.Tick(ctx); ran {
		t.Fatal("second instance ran while the first holds the lock")
	}
}

func TestRateLimitCapsDailyPushes(t *testing.T) {
	now := time.Date(2026, 12, 5, 18, 20, 0, 0, ist)
	dev := &fakeDevices{}
	r := newRig(t, now, dev)
	u, _, _ := seedUser(t, r.store, nil)
	// Pretend the user already got the daily cap today.
	key := pushKey(u.ID, now)
	for i := 0; i < DailyPushCap; i++ {
		if err := r.w.d.Limiter.Add(context.Background(), key, PushCounterTTL); err != nil {
			t.Fatal(err)
		}
	}
	rep, _, _ := r.w.Tick(context.Background())
	if rep.Sent != 0 || rep.Suppressed["rate_limited"] != 1 {
		t.Fatalf("rate limit: %+v", rep)
	}
}
