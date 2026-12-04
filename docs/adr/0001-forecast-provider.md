# ADR-0001: Forecast provider

- Status: Accepted (with a launch blocker, see PROVIDERS.md)
- Date: 2026-12-04

## Context

The product needs hourly forecast values (temperature, apparent temperature, precipitation probability and amount, wind and gusts, UV, weather code, sunrise, sunset), hourly European AQI, and place search. Requests come from every saved place, and the forecast is cached per rounded coordinate, so request volume is driven by unique places rather than users.

## Decision

Use **Open-Meteo** for forecast, air quality, and geocoding, behind `ForecastProvider`, `AirQualityProvider`, and `Geocoder` interfaces. Map the vendor payload to `model.HourForecast` in `provider/openmeteo`. Run the production build on a **paid Open-Meteo plan** with a server-side key.

## Consequences

- One vendor covers all three roles, with a simple JSON API, hourly UV and AQI, and no per-request signing.
- Licensing needs a paid plan before commercial launch. This is a launch blocker tracked in PROVIDERS.md.
- Vendor lock-in is limited because only the adapter knows the vendor format. Scoring and the cache see `model` types.

## Alternatives considered

- **Apple WeatherKit (REST, server-side JWT)**: strong data and Apple-native, but it needs an Apple developer account for every environment, has a per-call price, and gives no AQI, so a second AQI vendor would still be needed.
- **Google Weather API**: good coverage, but it is a separate billing account and does not cover AQI in the same call.
- **NOAA/NWS**: free and US-only. Not suitable for a global product.
- **Commercial aggregators (Tomorrow.io, Visual Crossing)**: fine for licensing, but a higher cost per call. Revisit when Open-Meteo volume or terms become a problem.

## Revisit when

Launch volume exceeds the paid plan's limits, or a provider changes its terms.
