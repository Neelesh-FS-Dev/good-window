// Package cache stores normalized forecasts in Redis with stale-while-revalidate
// (ADR-0002). Keys use coordinates rounded to two decimal places.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"goodwind/api/internal/model"
	"goodwind/api/internal/provider"
)

// Options are the TTLs from ADR-0002.
type Options struct {
	ForecastFresh time.Duration
	ForecastHard  time.Duration
	AirFresh      time.Duration
	AirHard       time.Duration
	RefreshLock   time.Duration
	MaxBackground int // concurrent background refreshes per process
}

// DefaultOptions returns the ADR-0002 values.
func DefaultOptions() Options {
	return Options{
		ForecastFresh: 30 * time.Minute,
		ForecastHard:  6 * time.Hour,
		AirFresh:      60 * time.Minute,
		AirHard:       12 * time.Hour,
		RefreshLock:   15 * time.Second,
		MaxBackground: 32,
	}
}

// Envelope wraps a cached value with the timestamps the UI displays.
type Envelope[T any] struct {
	Value      T         `json:"value"`
	FetchedAt  time.Time `json:"fetched_at"`
	FreshUntil time.Time `json:"fresh_until"`
}

// Observer receives cache outcomes: result is hit, stale, miss, refresh_skipped, or error.
type Observer func(cache, result string)

// Cache is safe for concurrent use.
type Cache struct {
	rdb     *redis.Client
	fc      provider.ForecastProvider
	aq      provider.AirQualityProvider
	opts    Options
	now     func() time.Time
	sf      singleflight.Group
	bg      chan struct{}
	observe Observer
	log     *slog.Logger
}

// New builds a cache. observe may be nil.
func New(rdb *redis.Client, fc provider.ForecastProvider, aq provider.AirQualityProvider,
	opts Options, observe Observer, log *slog.Logger) *Cache {
	if observe == nil {
		observe = func(string, string) {}
	}
	return &Cache{
		rdb: rdb, fc: fc, aq: aq, opts: opts, now: time.Now,
		bg: make(chan struct{}, opts.MaxBackground), observe: observe, log: log,
	}
}

// Round2 rounds a coordinate to two decimal places (about 1.1 km).
func Round2(v float64) float64 { return math.Round(v*100) / 100 }

// Key is the cache key for a kind ("fc" or "aq") and coordinate.
func Key(kind string, lat, lon float64) string {
	return fmt.Sprintf("%s:v1:%.2f,%.2f", kind, Round2(lat), Round2(lon))
}

// spec describes one cached item.
type spec[T any] struct {
	kind  string
	key   string
	fresh time.Duration
	hard  time.Duration
	fetch func(context.Context) (T, error)
}

// Forecast returns the forecast for a coordinate. stale is true when the value
// is past its fresh window; a background refresh is then started.
func (c *Cache) Forecast(ctx context.Context, lat, lon float64) (Envelope[model.Forecast], bool, error) {
	lat, lon = Round2(lat), Round2(lon)
	return getOrFetch(ctx, c, c.forecastSpec(lat, lon))
}

// AirQuality returns hourly European AQI, with the same semantics as Forecast.
func (c *Cache) AirQuality(ctx context.Context, lat, lon float64) (Envelope[model.AirQuality], bool, error) {
	lat, lon = Round2(lat), Round2(lon)
	return getOrFetch(ctx, c, c.airSpec(lat, lon))
}

// RefreshForecast fetches and stores a forecast regardless of freshness (worker use).
func (c *Cache) RefreshForecast(ctx context.Context, lat, lon float64) error {
	_, err := refreshNow(ctx, c, c.forecastSpec(Round2(lat), Round2(lon)))
	return err
}

// RefreshAirQuality is the air-quality counterpart of RefreshForecast.
func (c *Cache) RefreshAirQuality(ctx context.Context, lat, lon float64) error {
	_, err := refreshNow(ctx, c, c.airSpec(Round2(lat), Round2(lon)))
	return err
}

func (c *Cache) forecastSpec(lat, lon float64) spec[model.Forecast] {
	return spec[model.Forecast]{
		kind: "fc", key: Key("fc", lat, lon), fresh: c.opts.ForecastFresh, hard: c.opts.ForecastHard,
		fetch: func(ctx context.Context) (model.Forecast, error) { return c.fc.Forecast(ctx, lat, lon) },
	}
}

func (c *Cache) airSpec(lat, lon float64) spec[model.AirQuality] {
	return spec[model.AirQuality]{
		kind: "aq", key: Key("aq", lat, lon), fresh: c.opts.AirFresh, hard: c.opts.AirHard,
		fetch: func(ctx context.Context) (model.AirQuality, error) { return c.aq.AirQuality(ctx, lat, lon) },
	}
}

func getOrFetch[T any](ctx context.Context, c *Cache, s spec[T]) (Envelope[T], bool, error) {
	if env, ok := load[T](ctx, c, s.kind, s.key); ok {
		if c.now().Before(env.FreshUntil) {
			c.observe(s.kind, "hit")
			return env, false, nil
		}
		c.observe(s.kind, "stale")
		startBackgroundRefresh(c, s)
		return env, true, nil
	}

	c.observe(s.kind, "miss")
	// singleflight collapses concurrent misses for one key within this process.
	res, err, _ := c.sf.Do(s.key, func() (any, error) {
		return refreshNow(ctx, c, s)
	})
	if err != nil {
		return Envelope[T]{}, false, err
	}
	return res.(Envelope[T]), false, nil
}

// refreshNow fetches from the provider and writes the envelope.
func refreshNow[T any](ctx context.Context, c *Cache, s spec[T]) (Envelope[T], error) {
	v, err := s.fetch(ctx)
	if err != nil {
		return Envelope[T]{}, err
	}
	now := c.now().UTC()
	env := Envelope[T]{Value: v, FetchedAt: now, FreshUntil: now.Add(s.fresh)}
	raw, err := json.Marshal(env)
	if err != nil {
		return Envelope[T]{}, fmt.Errorf("encode %s: %w", s.kind, err)
	}
	if err := c.rdb.Set(ctx, s.key, raw, s.hard).Err(); err != nil {
		// A write failure only costs a future cache miss. The fresh value is still returned.
		c.log.Warn("cache write failed", "key", s.key, "err", err)
	}
	return env, nil
}

// load reads an envelope. Any Redis error is treated as a miss.
func load[T any](ctx context.Context, c *Cache, kind, key string) (Envelope[T], bool) {
	var env Envelope[T]
	raw, err := c.rdb.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return env, false
	}
	if err != nil {
		c.observe(kind, "error")
		c.log.Warn("cache read failed", "kind", kind, "err", err)
		return env, false
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		c.log.Warn("cache entry corrupt; treating as miss", "key", key, "err", err)
		return env, false
	}
	return env, true
}

// startBackgroundRefresh refreshes a stale key at most once across processes
// (Redis lock) and at most MaxBackground times per process. Otherwise it is skipped.
func startBackgroundRefresh[T any](c *Cache, s spec[T]) {
	select {
	case c.bg <- struct{}{}:
	default:
		c.observe(s.kind, "refresh_skipped")
		return
	}
	go func() {
		defer func() { <-c.bg }()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		lock := "lock:" + s.key
		ok, err := c.rdb.SetNX(ctx, lock, "1", c.opts.RefreshLock).Result()
		if err != nil || !ok {
			return
		}
		defer c.rdb.Del(context.Background(), lock)
		if _, err := refreshNow(ctx, c, s); err != nil {
			c.log.Warn("background refresh failed", "kind", s.kind, "err", err)
		}
	}()
}
