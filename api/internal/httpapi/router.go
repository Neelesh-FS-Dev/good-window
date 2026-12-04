// Package httpapi is the /v1 REST layer. Handlers validate input, call the service,
// and map results to the contract in api/openapi/openapi.yaml.
package httpapi

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"goodwind/api/internal/auth"
	"goodwind/api/internal/observability"
	"goodwind/api/internal/ratelimit"
	"goodwind/api/internal/service"
)

// Deps are everything the router needs.
type Deps struct {
	Service     *service.Service
	Tokens      *auth.Manager
	Limiter     *ratelimit.Limiter // nil disables rate limiting (tests)
	Metrics     *observability.Metrics
	Log         *slog.Logger
	CORSOrigins []string
	TrustProxy  bool
	Spec        []byte
	// Readiness checks, keyed by dependency name (postgres, redis).
	Readiness map[string]func(context.Context) error
}

// Handler holds the dependencies for every route.
type Handler struct {
	svc        *service.Service
	tokens     *auth.Manager
	limiter    *ratelimit.Limiter
	log        *slog.Logger
	trustProxy bool
	spec       []byte
	ready      map[string]func(context.Context) error
}

// NewRouter builds the full HTTP handler.
func NewRouter(d Deps) *chi.Mux {
	h := &Handler{
		svc: d.Service, tokens: d.Tokens, limiter: d.Limiter, log: d.Log,
		trustProxy: d.TrustProxy, spec: d.Spec, ready: d.Readiness,
	}

	r := chi.NewRouter()
	r.Use(observe(d.Log, d.Metrics))
	r.Use(recoverer(d.Log))
	r.Use(securityHeaders)
	r.Use(cors(d.CORSOrigins))
	r.Use(middleware.Timeout(15 * time.Second))

	r.Get("/healthz", h.healthz)
	r.Get("/readyz", h.readyz)
	r.Get("/openapi.yaml", h.openapi)

	r.Route("/v1", func(v1 chi.Router) {
		v1.Get("/sources", h.listSources)
		v1.With(h.rateLimit("anon", 5, time.Hour, ipKey(h))).Post("/auth/anonymous", h.createAnonymous)
		v1.With(h.rateLimit("refresh", 30, time.Minute, ipKey(h))).Post("/auth/refresh", h.refresh)
		v1.With(h.rateLimit("logout", 30, time.Minute, ipKey(h))).Post("/auth/logout", h.logout)

		v1.Group(func(p chi.Router) {
			p.Use(h.authenticate)
			p.Use(h.rateLimit("user", 300, time.Minute, userKey))

			p.Get("/me", h.getMe)
			p.Delete("/me", h.deleteMe)
			p.Get("/me/export", h.exportMe)

			p.With(h.rateLimit("geocode", 30, time.Minute, userKey)).Get("/geocode", h.geocode)

			p.Get("/locations", h.listLocations)
			p.Post("/locations", h.createLocation)
			p.Put("/locations/order", h.reorderLocations)
			p.Get("/locations/{id}", h.getLocation)
			p.Patch("/locations/{id}", h.renameLocation)
			p.Delete("/locations/{id}", h.deleteLocation)
			p.Get("/locations/{id}/forecast", h.getForecast)

			p.Get("/preferences", h.getPreferences)
			p.Put("/preferences", h.putPreferences)

			p.Get("/activities", h.getActivities)
			p.Put("/activities", h.putActivities)
			p.With(h.rateLimit("preview", 60, time.Minute, userKey)).Post("/scores/preview", h.previewScores)

			p.Get("/alerts", h.listAlerts)
			p.Post("/alerts", h.createAlert)
			p.Patch("/alerts/{id}", h.updateAlert)
			p.Delete("/alerts/{id}", h.deleteAlert)

			p.Post("/devices", h.registerDevice)
			p.Delete("/devices/{id}", h.deleteDevice)
		})
	})
	return r
}
