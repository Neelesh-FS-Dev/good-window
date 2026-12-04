# ADR-0002: Forecast and air-quality caching

- Status: Accepted
- Date: 2026-12-04

## Context

Each forecast request is expensive (provider latency, rate limits, paid calls). Users open the app many times a day, and many users share nearby places. The spec asks for a TTL of about 30–60 minutes, stale-while-revalidate, and a longer TTL for air quality.

## Decision

- **Key**: coordinates rounded to **2 decimal places** (about 1.1 km), so places in the same neighborhood share a cache entry. Forecast key: `fc:v1:{lat},{lon}`. Air quality key: `aq:v1:{lat},{lon}`.
- **Forecast**: fresh for **30 min**. Hard expiry (Redis TTL) **6 h**. Between 30 min and 6 h, the cached value is served with `source.stale = true` and a background refresh starts. The refresh uses a Redis lock (`SET NX PX 15s`) so one refresh runs per key.
- **Air quality**: fresh for **60 min**. Hard expiry **12 h**. Its source publishes hourly values, and the air-quality timestamp is shown separately.
- **Envelope**: each entry stores `fetched_at`, `fresh_until`, the provider name, and the normalized values. The envelope carries the timestamps the UI displays.
- **Metrics**: `cache_requests_total{cache,result}` with result `hit`, `stale`, `miss`, and `error`.

## Consequences

- Most reads are a single Redis GET, which keeps p95 under 200 ms for cached reads.
- Rounding means a place's forecast may come from a point up to about 1 km away. For weather at walking scale this is acceptable. The scoring uses the place's own time zone, which is stored per location.
- Stale data can be up to 6 hours old. The UI always shows the timestamp and a stale badge.

## Alternatives considered

- **Per-location cache keys (4 dp)**: accurate, but many more provider calls and no sharing.
- **Refresh-ahead only (no SWR)**: simpler, but a cache miss at a bad moment blocks the request.
- **Postgres as cache**: adds write load to the system of record.
