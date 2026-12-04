// Package app wires the production dependency graph shared by cmd/api and cmd/worker.
package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/redis/go-redis/v9"

	"goodwind/api/internal/auth"
	"goodwind/api/internal/cache"
	"goodwind/api/internal/config"
	"goodwind/api/internal/observability"
	"goodwind/api/internal/provider/openmeteo"
	"goodwind/api/internal/push"
	"goodwind/api/internal/ratelimit"
	"goodwind/api/internal/service"
	"goodwind/api/internal/store"
)

// Core is everything both processes need.
type Core struct {
	Cfg     config.Config
	Log     *slog.Logger
	Metrics *observability.Metrics
	Store   *store.Store
	Redis   *redis.Client
	Cache   *cache.Cache
	Limiter *ratelimit.Limiter
	Tokens  *auth.Manager
	Service *service.Service
	Push    push.Router
	Geo     *openmeteo.Geocoder
	Close   func()
}

// Open builds the core. It migrates the database and fails if a dependency is unreachable.
func Open(ctx context.Context, cfg config.Config, out io.Writer) (*Core, error) {
	log := observability.NewLogger(cfg.LogLevel, out)
	metrics := observability.NewMetrics()

	var closers []func()
	closeAll := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}

	flush, err := observability.InitSentry(cfg.SentryDSN, cfg.Env, version())
	if err != nil {
		return nil, fmt.Errorf("sentry: %w", err)
	}
	closers = append(closers, flush)

	shutdownTrace, err := observability.InitTracing(ctx, cfg.OTLPEndpoint, cfg.ServiceName)
	if err != nil {
		return nil, fmt.Errorf("tracing: %w", err)
	}
	closers = append(closers, func() { _ = shutdownTrace(context.Background()) })

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		closeAll()
		return nil, fmt.Errorf("postgres: %w", err)
	}
	closers = append(closers, st.Close)
	if err := store.Migrate(ctx, st.Pool()); err != nil {
		closeAll()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	ropts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		closeAll()
		return nil, fmt.Errorf("redis url: %w", err)
	}
	rdb := redis.NewClient(ropts)
	closers = append(closers, func() { _ = rdb.Close() })
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		closeAll()
		return nil, fmt.Errorf("redis: %w", err)
	}

	policy := providerPolicy(cfg.ProviderTimeout)
	fc, aq, geo := openmeteo.New(openmeteo.Config{
		ForecastURL:  cfg.OpenMeteoForecastURL,
		AirURL:       cfg.OpenMeteoAirURL,
		GeocodingURL: cfg.OpenMeteoGeocodeURL,
		APIKey:       cfg.OpenMeteoAPIKey,
		Policy:       policy,
		Observe:      metrics.ProviderObserver(),
	})

	c := cache.New(rdb, fc, aq, cache.DefaultOptions(), metrics.CacheObserver(), log)
	tokens, err := auth.NewManager(cfg.JWTSigningKey, cfg.JWTPreviousKeys...)
	if err != nil {
		closeAll()
		return nil, err
	}
	limiter := ratelimit.New(rdb, log)

	svc := service.New(service.Deps{
		Store: st, Cache: c, Geo: geo, Tokens: tokens, Log: log,
	})

	return &Core{
		Cfg: cfg, Log: log, Metrics: metrics, Store: st, Redis: rdb, Cache: c,
		Limiter: limiter, Tokens: tokens, Service: svc, Geo: geo,
		Push:  buildPush(cfg, log),
		Close: closeAll,
	}, nil
}

// buildPush selects real senders when credentials are configured, and logs otherwise.
func buildPush(cfg config.Config, log *slog.Logger) push.Router {
	var r push.Router
	r.IOS = push.LogSender{Log: log}
	r.Android = push.LogSender{Log: log}
	if cfg.PushDryRun {
		return r
	}
	if cfg.APNsKeyPath != "" {
		a, err := push.NewAPNs(cfg.APNsKeyPath, cfg.APNsKeyID, cfg.APNsTeamID, cfg.APNsBundleID, cfg.APNsProd, "")
		if err != nil {
			log.Error("APNs disabled: bad configuration", "err", err)
		} else {
			r.IOS = a
		}
	} else {
		log.Warn("APNs not configured; iOS alerts are logged, not sent")
	}
	if cfg.FCMCredsPath != "" {
		f, err := push.NewFCM(cfg.FCMProjectID, cfg.FCMCredsPath, "", "")
		if err != nil {
			log.Error("FCM disabled: bad configuration", "err", err)
		} else {
			r.Android = f
		}
	} else {
		log.Warn("FCM not configured; Android alerts are logged, not sent")
	}
	return r
}

// Readiness returns the dependency checks for /readyz.
func (c *Core) Readiness() map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"postgres": func(ctx context.Context) error { return c.Store.Pool().Ping(ctx) },
		"redis":    func(ctx context.Context) error { return c.Redis.Ping(ctx).Err() },
	}
}

// ServeMetrics serves /metrics on addr until ctx is done.
func ServeMetrics(ctx context.Context, addr string, m *observability.Metrics, log *slog.Logger) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", m.Handler())
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("metrics server stopped", "err", err)
	}
}

// Stdout is the default log sink.
var Stdout io.Writer = os.Stdout
