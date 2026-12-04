package cache

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"goodwind/api/internal/model"
	"goodwind/api/internal/provider/mock"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

type harness struct {
	c   *Cache
	mr  *miniredis.Miniredis
	fc  *mock.Forecast
	aq  *mock.AirQuality
	obs *sync.Map // result key -> count
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	h := &harness{mr: mr, fc: &mock.Forecast{}, aq: &mock.AirQuality{}, obs: &sync.Map{}}
	observe := func(cache, result string) {
		v, _ := h.obs.LoadOrStore(cache+"/"+result, new(atomic.Int32))
		v.(*atomic.Int32).Add(1)
	}
	h.c = New(rdb, h.fc, h.aq, DefaultOptions(), observe, discard)
	return h
}

func (h *harness) count(key string) int32 {
	v, ok := h.obs.Load(key)
	if !ok {
		return 0
	}
	return v.(*atomic.Int32).Load()
}

func TestRound2AndKey(t *testing.T) {
	if got := Key("fc", 18.5201, 73.8599); got != "fc:v1:18.52,73.86" {
		t.Fatalf("Key = %q", got)
	}
	if Key("fc", 18.5249, 73.8551) != Key("fc", 18.5201, 73.8599) {
		t.Fatal("nearby coordinates should share a key")
	}
}

func TestMissThenHit(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, stale, err := h.c.Forecast(ctx, 18.52, 73.86); err != nil || stale {
		t.Fatalf("first call: stale=%v err=%v", stale, err)
	}
	if _, stale, err := h.c.Forecast(ctx, 18.52, 73.86); err != nil || stale {
		t.Fatalf("second call: stale=%v err=%v", stale, err)
	}
	if n := h.fc.Calls.Load(); n != 1 {
		t.Fatalf("provider calls = %d, want 1", n)
	}
	if h.count("fc/miss") != 1 || h.count("fc/hit") != 1 {
		t.Fatalf("observer counts miss=%d hit=%d", h.count("fc/miss"), h.count("fc/hit"))
	}
}

func TestRoundedCoordinatesShareEntry(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	_, _, _ = h.c.Forecast(ctx, 18.5201, 73.8599)
	_, _, _ = h.c.Forecast(ctx, 18.5249, 73.8551)
	if n := h.fc.Calls.Load(); n != 1 {
		t.Fatalf("provider calls = %d, want 1 (same 2dp key)", n)
	}
}

func TestConcurrentMissesCollapse(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.fc.Fn = func(ctx context.Context, lat, lon float64) (model.Forecast, error) {
		<-release
		return mock.Hours(time.Now()), nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = h.c.Forecast(context.Background(), 10, 10)
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := h.fc.Calls.Load(); n != 1 {
		t.Fatalf("provider calls = %d, want 1 (singleflight)", n)
	}
}

func TestStaleServesOldValueAndRefreshesInBackground(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	base := time.Now().UTC()
	h.c.now = func() time.Time { return base }
	if _, _, err := h.c.Forecast(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	// Move past the 30-minute fresh window but before the 6-hour hard expiry.
	h.c.now = func() time.Time { return base.Add(31 * time.Minute) }
	env, stale, err := h.c.Forecast(ctx, 1, 2)
	if err != nil || !stale {
		t.Fatalf("want stale value, got stale=%v err=%v", stale, err)
	}
	if env.FetchedAt.IsZero() {
		t.Fatal("stale envelope lost fetched_at")
	}
	// Background refresh should call the provider again.
	deadline := time.Now().Add(2 * time.Second)
	for h.fc.Calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.fc.Calls.Load() < 2 {
		t.Fatal("background refresh did not run")
	}
	if h.count("fc/stale") != 1 {
		t.Fatalf("stale count = %d", h.count("fc/stale"))
	}
}

func TestHardExpiryIsAMiss(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	_, _, _ = h.c.Forecast(ctx, 1, 2)
	h.mr.FastForward(7 * time.Hour)
	if _, stale, err := h.c.Forecast(ctx, 1, 2); err != nil || stale {
		t.Fatalf("after hard expiry want fresh fetch, got stale=%v err=%v", stale, err)
	}
	if h.fc.Calls.Load() != 2 {
		t.Fatalf("provider calls = %d, want 2", h.fc.Calls.Load())
	}
}

func TestRedisDownFallsBackToProvider(t *testing.T) {
	h := newHarness(t)
	h.mr.Close()
	env, _, err := h.c.Forecast(context.Background(), 1, 2)
	if err != nil {
		t.Fatalf("Redis down should not fail the request: %v", err)
	}
	if len(env.Value.Hours) == 0 {
		t.Fatal("expected provider value")
	}
	if h.count("fc/error") == 0 {
		t.Fatal("redis error not observed")
	}
}

func TestProviderErrorIsReturned(t *testing.T) {
	h := newHarness(t)
	want := errors.New("boom")
	h.fc.Fn = func(context.Context, float64, float64) (model.Forecast, error) { return model.Forecast{}, want }
	if _, _, err := h.c.Forecast(context.Background(), 1, 2); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestAirQualityUsesOwnKeyAndTTL(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	_, _, _ = h.c.AirQuality(ctx, 5, 6)
	if !h.mr.Exists("aq:v1:5.00,6.00") {
		t.Fatal("expected aq key")
	}
	ttl := h.mr.TTL("aq:v1:5.00,6.00")
	if ttl != 12*time.Hour {
		t.Fatalf("aq hard TTL = %v, want 12h", ttl)
	}
}
