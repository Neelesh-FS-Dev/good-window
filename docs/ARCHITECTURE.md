# Architecture

## Components

```mermaid
flowchart LR
  subgraph Device
    App[Expo app<br/>React Native + Reanimated]
    Store[(AsyncStorage<br/>last known forecast)]
    Secure[(SecureStore<br/>refresh token)]
    App --- Store
    App --- Secure
  end

  App -- HTTPS /v1 + bearer --> API

  subgraph Backend
    API[api<br/>Go, chi]
    Worker[worker<br/>Go scheduler]
    Scoring[[scoring engine<br/>pure functions]]
    API --> Scoring
    Worker --> Scoring
    API --> Cache
    Worker --> Cache
    Worker --> Push
  end

  API --> PG[(PostgreSQL 16)]
  Worker --> PG
  Cache[(Redis<br/>forecast cache, locks, rate limits)]
  Worker --> Cache

  Cache --> Adapters
  API --> Adapters
  subgraph Adapters[Provider adapters<br/>timeouts, retry, breaker]
    FP[ForecastProvider]
    AQ[AirQualityProvider]
    GC[Geocoder]
  end
  Adapters --> OM[(Open-Meteo<br/>forecast, air quality, geocoding)]

  Push --> APNs[(APNs)]
  Push --> FCM[(FCM HTTP v1)]
  APNs --> App
  FCM --> App

  API -. traces, metrics, logs .-> Obs[(OpenTelemetry, Prometheus, Sentry)]
  Worker -. .-> Obs
```

## Services

| Binary | Role | Scales by |
|---|---|---|
| `api` (`cmd/api`) | Serves `/v1`, `/healthz`, `/readyz`, `/metrics`. Reads the forecast cache and computes scores on request. | Horizontal, stateless |
| `worker` (`cmd/worker`) | Refreshes forecasts for active locations, evaluates alert rules, sends pushes. | Horizontal. A Redis lock makes one instance the scheduler leader at a time. Other instances stand by. |

Both binaries use the same `internal/` packages and read the same environment variables (see README).

## Layers (`api/internal`)

| Package | Responsibility | Depends on |
|---|---|---|
| `scoring` | Pure scoring and window logic. No I/O. | nothing |
| `model` | Normalized forecast types shared across layers | nothing |
| `provider` | `ForecastProvider`, `AirQualityProvider`, `Geocoder` interfaces, retry/breaker wrapper | model |
| `provider/openmeteo` | Open-Meteo adapter, maps the vendor payload to `model` | provider, model |
| `provider/mock` | In-memory fakes for tests | provider, model |
| `cache` | Stale-while-revalidate forecast cache over Redis | provider, model |
| `ratelimit` | Redis fixed-window counters | Redis |
| `store` | PostgreSQL repositories (pgx) and embedded migrations | model |
| `auth` | Access JWT (HS256) and refresh token rotation | store |
| `service` | Use cases: forecasts, previews, locations, alerts, account lifecycle | scoring, cache, store, auth |
| `httpapi` | chi router, handlers, validation, middleware, error mapping | service |
| `worker` | Scheduler, alert evaluator, rate limiting for pushes | service, push |
| `push` | APNs (HTTP/2, token auth) and FCM HTTP v1 senders | none |
| `observability` | slog JSON logger, Prometheus metrics, OpenTelemetry tracer, Sentry | none |
| `config` | Environment parsing and validation (fails fast) | none |

Handlers never call providers directly. Everything goes through `service`.

## Request path (`GET /v1/locations/{id}/forecast`)

1. Middleware: request ID, structured log, security headers, CORS allow-list, auth, per-user rate limit.
2. Handler validates `activity` and the location ID, and checks ownership in `store`.
3. `service.Forecast` reads the location's rounded coordinate and asks `cache`.
4. `cache` returns fresh data immediately. Stale data is returned with `stale = true`, and a background refresh starts under a Redis lock. On a miss, the provider is called through the retry/breaker wrapper.
5. `scoring` scores the 48 hours with the user's tolerance for that activity and the caps in `SCORING.md`.
6. The handler returns the response. Attribution and fetch times come from the cache envelope.

Target: p95 under 200 ms for cached reads (k6 test in `k6/cached-reads.js`).

## Caching strategy

See [ADR-0002](adr/0002-caching.md). Summary:

- Key: `fc:v1:{lat2}:{lon2}` and `aq:v1:{lat2}:{lon2}`, coordinates rounded to 2 decimal places (about 1.1 km).
- Forecast: fresh for 30 minutes, hard expiry 6 hours. Stale data is served while a refresh runs.
- Air quality: fresh for 60 minutes, hard expiry 12 hours. It changes slowly and is shown with its own timestamp.

## Failure handling

| Failure | Behavior |
|---|---|
| Provider timeout or 5xx | Retried up to 3 times with exponential backoff and jitter (base 200 ms, cap 2 s). Each attempt has a 3 s timeout. |
| Breaker open | Calls fail fast for 30 s. The cache serves stale data if it exists. |
| Provider down, no cache | `502 provider_unavailable`. The app shows the last device-cached forecast with its timestamp. |
| Air quality down | Forecast is still returned. AQI factor is dropped and `partial = true`. |
| Redis down | `/readyz` reports `unavailable`. Cache reads fall back to the provider with the breaker. Rate limiting fails open and logs a warning. |
| PostgreSQL down | `/readyz` reports `unavailable`. Writes return 500 with a request ID. |
| Push send fails | Retried by the next worker run (the delivery row is not written until success). Permanent errors (`Unregistered`, `NotRegistered`) delete the device. |

## Security

- Provider keys live only in server environment variables. The client never sees a provider URL or key.
- Tokens: access JWT (HS256, 15 min, `aud=goodwind-api`) and opaque refresh tokens (256-bit, stored as SHA-256 hashes, rotated, reuse detection). See [ADR-0004](adr/0004-auth.md).
- All SQL uses parameters (pgx placeholders). No string-built queries.
- Input validation runs at the edge, with `go-playground/validator` tags and explicit range checks.
- Location precision: coordinates are stored to 4 decimal places, and the forecast uses 2.
- CORS: an explicit origin allow-list from configuration. Mobile apps do not need CORS, so the default is an empty list.
- Security headers: `Strict-Transport-Security`, `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` on user data, `Referrer-Policy: no-referrer`, `Content-Security-Policy: default-src 'none'` for JSON responses.
- Data export and deletion: `GET /v1/me/export` and `DELETE /v1/me`.

## Observability

- Logs: `log/slog` JSON. Every line has `request_id`, `user_id` where known, `route`, `status`, `duration_ms`.
- Traces: OpenTelemetry spans for the HTTP handler, each provider call, cache, and each DB query. Exported over OTLP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- Metrics (Prometheus, `/metrics` on a separate port in production): `provider_request_duration_seconds{provider,op}`, `provider_errors_total{provider,op,kind}`, `cache_requests_total{cache,result}` (hit, stale, miss), `alert_deliveries_total{platform,result}`, `http_request_duration_seconds{route,status}`.
- Errors: Sentry on server (`SENTRY_DSN`) and on the app (`EXPO_PUBLIC_SENTRY_DSN`).

## Open items

- Commercial licensing for Open-Meteo. See [PROVIDERS.md](PROVIDERS.md). Blocking before launch.
- Which Apple and Google push credentials the release team will hold.
- Whether a second forecast provider (for example, Apple WeatherKit) is needed for resilience. The adapter interface already supports it.
