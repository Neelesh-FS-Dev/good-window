// Package observability wires structured logging, Prometheus metrics,
// OpenTelemetry tracing, and Sentry. Each exporter is off unless configured.
package observability

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// Metrics are the Prometheus collectors named in docs/ARCHITECTURE.md.
type Metrics struct {
	Registry         *prometheus.Registry
	HTTPRequests     *prometheus.CounterVec
	HTTPDuration     *prometheus.HistogramVec
	ProviderLatency  *prometheus.HistogramVec
	ProviderErrors   *prometheus.CounterVec
	CacheRequests    *prometheus.CounterVec
	PushDeliveries   *prometheus.CounterVec
	AlertsSuppressed *prometheus.CounterVec
}

// NewMetrics registers collectors on a fresh registry.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	m := &Metrics{
		Registry: reg,
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total", Help: "HTTP requests by route and status."}, []string{"route", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_request_duration_seconds", Help: "HTTP request latency.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 5}}, []string{"route", "status"}),
		ProviderLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "provider_request_duration_seconds", Help: "Upstream provider latency.",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 3, 5}}, []string{"provider", "op", "outcome"}),
		ProviderErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "provider_errors_total", Help: "Upstream provider failures."}, []string{"provider", "op", "outcome"}),
		CacheRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "cache_requests_total", Help: "Cache outcomes: hit, stale, miss, error, refresh_skipped."}, []string{"cache", "result"}),
		PushDeliveries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "alert_deliveries_total", Help: "Alert push outcomes by platform."}, []string{"platform", "result"}),
		AlertsSuppressed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "alerts_suppressed_total", Help: "Alerts not sent, by reason."}, []string{"reason"}),
	}
	reg.MustRegister(m.HTTPRequests, m.HTTPDuration, m.ProviderLatency, m.ProviderErrors,
		m.CacheRequests, m.PushDeliveries, m.AlertsSuppressed)
	return m
}

// Handler serves /metrics.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}

// CacheObserver adapts cache outcomes to the counter.
func (m *Metrics) CacheObserver() func(cache, result string) {
	return func(cache, result string) { m.CacheRequests.WithLabelValues(cache, result).Inc() }
}

// ProviderObserver adapts provider.Guard outcomes to metrics.
func (m *Metrics) ProviderObserver() func(provider, op, outcome string, d time.Duration) {
	return func(provider, op, outcome string, d time.Duration) {
		m.ProviderLatency.WithLabelValues(provider, op, outcome).Observe(d.Seconds())
		if outcome == "transient" || outcome == "permanent" || outcome == "breaker" {
			m.ProviderErrors.WithLabelValues(provider, op, outcome).Inc()
		}
	}
}

// NewLogger returns a JSON slog logger at the given level.
func NewLogger(level string, w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(strings.ToLower(level))); err != nil {
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl}))
}

// InitTracing sets up OTLP/HTTP export when endpoint is set. It returns a shutdown func.
// With no endpoint, spans are not exported and the no-op tracer is used.
func InitTracing(ctx context.Context, endpoint, service string) (func(context.Context) error, error) {
	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	exp, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint))
	if err != nil {
		return nil, err
	}
	res := resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(service))
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp), sdktrace.WithResource(res))
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

// InitSentry enables error reporting when dsn is set.
func InitSentry(dsn, env, release string) (func(), error) {
	if dsn == "" {
		return func() {}, nil
	}
	if err := sentry.Init(sentry.ClientOptions{
		Dsn: dsn, Environment: env, Release: release, AttachStacktrace: true,
		TracesSampleRate: 0,
	}); err != nil {
		return nil, err
	}
	return func() { sentry.Flush(2 * time.Second) }, nil
}

// CaptureError reports an unexpected error to Sentry (no-op when Sentry is off).
func CaptureError(err error, tags map[string]string) {
	if err == nil {
		return
	}
	sentry.WithScope(func(scope *sentry.Scope) {
		for k, v := range tags {
			scope.SetTag(k, v)
		}
		sentry.CaptureException(err)
	})
}
