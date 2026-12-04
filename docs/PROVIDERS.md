# Data providers: licensing and attribution

Status: **blocking for launch.** The development build uses Open-Meteo's free endpoint. That endpoint's terms restrict it to non-commercial use. A public, commercial release needs a paid Open-Meteo subscription and its API key. Legal or product owners must confirm this before release.

## Providers in use

| Role | Provider | Used for | Endpoint (default) | Key |
|---|---|---|---|---|
| Forecast | Open-Meteo Forecast API | hourly temperature, apparent temperature, precipitation probability and amount, wind speed and gusts, UV index, weather code, sunrise, sunset, time zone | `https://api.open-meteo.com/v1/forecast` | none on free tier. Commercial: subscription key |
| Air quality | Open-Meteo Air Quality API | hourly European AQI (CAMS) | `https://air-quality-api.open-meteo.com/v1/air-quality` | as above |
| Geocoding | Open-Meteo Geocoding API | place search | `https://geocoding-api.open-meteo.com/v1/search` | as above |

Base URLs and the key are environment variables (`OPEN_METEO_FORECAST_URL`, `OPEN_METEO_AIR_URL`, `OPEN_METEO_GEOCODING_URL`, `OPEN_METEO_API_KEY`). The commercial plan may use different hostnames. Confirm them in the subscription documentation and set the variables. No code change is needed.

## Licences and terms

| Source | Terms as we understand them | Action |
|---|---|---|
| Open-Meteo service | The free API is for **non-commercial use only**. Commercial use requires a paid plan. | Buy a commercial plan before the public launch. Set `OPEN_METEO_API_KEY` on the server only. |
| Open-Meteo data | The homepage states data is CC BY 4.0. The terms page limits the free service. The two statements are not fully reconciled in public sources. | Attribution is shown in the app regardless. Ask Open-Meteo to confirm in writing. |
| CAMS air quality data (Copernicus Atmosphere Monitoring Service) | Attribution to Copernicus/CAMS is required when the data is shown. | Show the attribution text below. Confirm the exact wording against the current CAMS terms. |

## Attribution strings (required in the app)

These are shown on the Settings screen (Data sources) and in the footer of the forecast screen.

- Forecast: **Weather data by Open-Meteo.com**, licence link `https://creativecommons.org/licenses/by/4.0/`.
- Air quality: **Air quality data: Copernicus Atmosphere Monitoring Service (CAMS) via Open-Meteo.com**.
- Geocoding: **Place search by Open-Meteo.com**.

`GET /v1/sources` returns these strings, so the app and the server agree. The server returns the forecast and air-quality attribution on every forecast response (`source.attribution`).

## Every displayed score must show

- The forecast fetch time (`source.forecast_fetched_at`).
- The air-quality fetch time, or "Air quality unavailable" (`source.air_quality_fetched_at`).
- The provider names (`source.forecast_provider`, `source.air_quality_provider`).

## Rate limits and retention

- The free endpoint has a documented daily, hourly, and per-minute limit. Production must use the commercial plan. The cache (ADR-0002) keeps request volume far below the limit at low traffic and is the main reason to keep the TTLs.
- Raw provider responses are not stored. Only normalized hourly values are cached, and only for their TTL.

## Replacing a provider

Implement `provider.ForecastProvider` and/or `provider.AirQualityProvider` (see `api/internal/provider/provider.go`), add a case in `config`, and run the adapter tests (`api/internal/provider/openmeteo/openmeteo_test.go`, which exercise retries, the circuit breaker and parsing against a fake server). Forecast values are mapped to `model.HourForecast`, so the scoring engine does not change. Record the change in an ADR.
