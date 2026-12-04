# Good Window

Good Window tells you when the weather is good for a walk, a run, a ride or outdoor dining, for the places you save. It sends one alert per good window and keeps the last forecast on the phone for offline use.

## Repository layout

| Path | What it is |
|---|---|
| `api/` | Go REST API (`/v1`) and a background worker that checks forecasts and sends alerts |
| `mobile/` | Expo (React Native, TypeScript) app for iOS and Android, plus a web export |
| `design/tokens.json` | Design tokens. The source for the app's colours, type and spacing |
| `docs/` | Architecture, data model, scoring specification, providers and licensing, ADRs |
| `k6/` | Load test for cached forecast reads |
| `.github/workflows/ci.yml` | CI: API checks and tests, mobile checks and tests |

## Architecture

```mermaid
flowchart LR
  App[Expo app] -- HTTPS /v1 --> API[Go API]
  API --> PG[(PostgreSQL)]
  API --> R[(Redis: forecast cache, rate limits)]
  Worker[Go worker] --> PG
  Worker --> R
  API -- forecast, air quality, geocoding --> OM[Open-Meteo]
  Worker -- forecast, air quality --> OM
  Worker -- APNs / FCM --> Push[Push services]
  Push --> App
```

The API and the worker share one wiring package (`api/internal/app`). Both use the same scoring engine (`api/internal/scoring`, version 1.0.0, see `docs/SCORING.md`). The worker takes a Redis leader lock, so only one worker evaluates alerts per tick.

## Prerequisites

- Go **1.26** or later (`api/go.mod` requires it; the Dockerfile and CI use `golang:1.26` and Go 1.26)
- Node **22** or later
- Docker (or Colima on macOS)
- For iOS: Xcode with an iOS simulator. For Android: Android Studio or the SDK with an emulator image
- Optional for the icon script: Python 3 with Pillow

## Setup

1. **Environment.** `cp .env.example .env` and set `JWT_SIGNING_KEY` to 32 or more random bytes, for example `openssl rand -hex 32`.

2. **Backend.** `docker compose up -d --build`. This starts PostgreSQL, Redis, the API and the worker. Check the API with `curl localhost:8090/healthz` and `curl localhost:8090/readyz`.

   Host ports (chosen to avoid common local services; change them in `docker-compose.yml` and `Makefile` if they clash on your machine):

   | Service | Host port |
   |---|---|
   | API | 8090 (container 8080) |
   | API metrics | 9090 |
   | Worker metrics | 9091 |
   | PostgreSQL | 25432 |
   | Redis | 6380 |

3. **API tests.** Create the test database once, then run the suite:

   ```sh
   docker compose exec postgres createdb -U goodwind goodwind_test
   make test
   ```

   `make test` runs every package with `-race` and `-p 1`, because the integration tests reset a shared schema and must not run in parallel. The target uses `postgres://goodwind:goodwind@127.0.0.1:25432/goodwind_test`.

4. **Lint.** `cd api && golangci-lint run ./...` (config: `api/.golangci.yml`).

5. **Mobile.** `cd mobile && npm ci`, then:

   ```sh
   echo "EXPO_PUBLIC_API_URL=http://localhost:8090" > .env.local
   npm run tokens && npm run typecheck && npm run lint && npm test
   npm start
   ```

   `.env.local` is gitignored. On a physical device, set `EXPO_PUBLIC_API_URL` to your machine's LAN address instead of `localhost`.

6. **Web build (optional).** `cd mobile && npx expo export -p web` writes a static build to `dist/`. Serve it with any static server.

## Load test

`k6/cached-reads.js` targets p95 under 200 ms at 50 requests per second for cached forecast reads. It creates a pool of users, each with its own address and place, because sign-up is limited per IP and the forecast endpoint is limited per user (300 requests per minute).

To run it locally, start the stack with the load-test override, which trusts `X-Forwarded-For`. Use it only on a local or test stack:

```sh
docker compose -f docker-compose.yml -f docker-compose.loadtest.yml up -d
k6 run -e BASE_URL=http://localhost:8090 -e USERS=40 k6/cached-reads.js
```

Measured on a local Docker stack (Colima on an Apple-silicon Mac, 4 CPUs and 6 GB for the VM), 40 users, 2 minutes at 50 requests per second: p95 57 ms, 0.00% failed requests, 6,000 of 6,000 checks passed. These numbers are from one machine and one run, not a capacity claim.

## Mobile app

- Seven screens: places, add a place, the 48-hour forecast (with an activity switcher and an offline banner), activities and tolerance, alerts, quiet hours, and settings (data sources, device alerts, data export, account deletion).
- Forecasts are cached per place and activity. When the network is down the app shows the saved forecast with the time it was saved.
- Colours, type and spacing come from `design/tokens.json` through `npm run tokens`. CI fails if the generated file is out of date.
- Accessibility: every score is announced with its rating word, not colour alone. Controls are at least 44 pt. Reduced motion turns off the loading pulse. Text scales with the system setting up to the token limit.
- Icons and the splash image are generated: `python3 scripts/generate-icons.py` from `mobile/` (needs Pillow).

## Release configuration

- **Sentry** (optional). Set `EXPO_PUBLIC_SENTRY_DSN` to enable error reporting. The Sentry Expo plugin logs a warning when `SENTRY_ORG` and `SENTRY_PROJECT` are missing (seen in this repo's builds). Source-map upload for release builds needs those two variables and `SENTRY_AUTH_TOKEN` on the build machine or in EAS secrets. I have not run a release upload, so that path is unverified.
- **EAS.** Profiles are in `mobile/eas.json`. Replace `extra.eas.projectId` in `mobile/app.json` with your EAS project ID before the first build.
- **Push.** Real delivery needs APNs or FCM credentials (see the variables below). Without them, alerts are logged, not sent.

## Environment variables (API and worker)

| Variable | Default | Notes |
|---|---|---|
| `ENV` | `development` | `production` enforces the checks below |
| `DATABASE_URL` | none (required) | PostgreSQL URL |
| `REDIS_URL` | none (required) | Redis URL |
| `JWT_SIGNING_KEY` | none (required) | 32 bytes or more |
| `JWT_SIGNING_KEY_PREVIOUS` | unset | accept tokens signed with the old key during rotation |
| `OPEN_METEO_API_KEY` | unset | required in production (commercial plan, see `docs/PROVIDERS.md`) |
| `OPEN_METEO_FORECAST_URL`, `OPEN_METEO_AIR_URL`, `OPEN_METEO_GEOCODING_URL` | public endpoints | change only with the commercial plan |
| `PROVIDER_TIMEOUT` | `3s` | between 0 and 10 s |
| `CORS_ALLOWED_ORIGINS` | unset | comma-separated allow list |
| `TRUST_PROXY_HEADERS` | `false` | only behind a proxy you control. The load-test override sets it to `true` |
| `PUSH_DRY_RUN` | `false` | logs pushes instead of sending them |
| `APNS_KEY_PATH`, `APNS_KEY_ID`, `APNS_TEAM_ID`, `APNS_BUNDLE_ID`, `APNS_PRODUCTION` | unset | iOS push (`.p8` key) |
| `FCM_PROJECT_ID`, `FCM_SERVICE_ACCOUNT_PATH` | unset | Android push |
| `WORKER_TICK` | `15m` | at least 1 m |
| `METRICS_ADDR`, `WORKER_METRICS_ADDR` | `:9090`, `:9091` | Prometheus `/metrics` |
| `SENTRY_DSN`, `OTEL_EXPORTER_OTLP_ENDPOINT` | unset | observability is off when unset |
| `LOG_LEVEL` | `info` | JSON logs to stdout |

Mobile (`EXPO_PUBLIC_*`): `EXPO_PUBLIC_API_URL` (required), `EXPO_PUBLIC_SENTRY_DSN` (optional).

## Attribution and licensing

Forecast data is from Open-Meteo.com (CC BY 4.0). Air quality data is from the Copernicus Atmosphere Monitoring Service (CAMS) via Open-Meteo.com. Place search uses Open-Meteo's geocoding API. The app shows these strings on every forecast and in Settings. The API returns them from `GET /v1/sources` and on each forecast response.

**Launch blocker:** the free Open-Meteo API is for non-commercial use only. A public release needs a commercial plan and `OPEN_METEO_API_KEY`. The CAMS wording also needs confirming against current terms. Details are in `docs/PROVIDERS.md`.

## Decisions (ADR index)

- [0001 Forecast provider](docs/adr/0001-forecast-provider.md)
- [0002 Caching](docs/adr/0002-caching.md)
- [0003 Scoring model](docs/adr/0003-scoring-model.md)
- [0004 Authentication](docs/adr/0004-auth.md)
- [0005 Alert de-duplication and rate limit](docs/adr/0005-alert-dedupe-and-rate-limit.md)

## Test status

| Layer | What it covers | How to run | Status |
|---|---|---|---|
| Go unit and integration | scoring, providers, cache, auth, store, worker (one alert per window, quiet hours, device removal, leader lock, daily cap), HTTP contract (every route checked against `openapi.yaml`) | `make test` | passing (run locally against Docker PostgreSQL and Redis) |
| Go lint | errcheck, staticcheck, gosec, errorlint and others | `golangci-lint run ./...` | 0 issues |
| Mobile unit | WCAG AA contrast for every token pair in both themes, offline cache, token refresh and single-flight, accessibility labels and touch targets | `npm test` | 64 passing, 80% statement coverage |
| Mobile typecheck, lint, bundles | TypeScript, ESLint, Metro bundles for Android and iOS | `npm run typecheck`, `npm run lint`, `npx expo export -p android` | passing |
| Load | cached forecast reads, p95 under 200 ms | k6, see above | measured once locally: p95 57 ms, 0% failed |
| End to end | add place, forecast, alert, offline | Maestro flows in `mobile/.maestro/` | written, **not yet run** (needs a simulator or emulator build) |
| CI workflow | `.github/workflows/ci.yml` | GitHub Actions | validated with actionlint, **not yet run on GitHub** |

## Known gaps

- **iOS native build on Xcode 27 is blocked.** The Pods build fails in `fmt` (a dependency of React Native 0.76) on Xcode 27's compiler. `mobile/plugins/withPodDeploymentTarget.js` already raises the deployment targets to iOS 15.1; the `fmt` failure needs a dependency upgrade or an older Xcode.
- **No Android emulator image is set up on this machine yet,** so the Maestro flows have not been run on a device.
- **Docker image** builds locally. It has not been run in a production-like environment.
- **Alert minimum score and hours** can be changed through the API but the app uses the defaults (score 60, 2 hours).
