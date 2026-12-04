# ADR-0005: Alert deduplication, quiet hours, and push rate limits

- Status: Accepted
- Date: 2026-12-04

## Context

The worker re-evaluates forecasts every 15 minutes. Forecast revisions can move a window's start by an hour, and the same window appears again on every run. Users must not get duplicate notifications, must not be woken at night, and must not be flooded.

## Decision

- **Dedup key**: `alert_deliveries (subscription_id, window_start)` is unique. Before sending, the evaluator also checks for an existing delivery for the same subscription whose window overlaps the candidate and whose `window_end` is within the last 48 hours. An overlap counts as the same window.
- **Quiet hours**: evaluated in the user's time zone. During quiet hours the worker sends nothing and records nothing, so the window is retried after quiet hours end.
- **Rate limit**: at most 4 alert pushes per user per UTC day. Counted in Redis (`rl:push:{user}:{YYYYMMDD}`, TTL 25 h), incremented only after a successful send so failures do not consume budget.
- **Ordering**: the delivery row is written only after the push provider accepts the message. A crash between send and write can cause one duplicate. The overlap check makes that rare.

## Consequences

- At-least-once with a narrow duplicate window. Duplicates are logged with `alert_duplicate_suppressed` so they can be measured.
- A user can miss a window if the daily budget is spent. The app's alert list shows the reason for the last suppressed alert.

## Alternatives considered

- **Exactly-once via a distributed transaction with APNs/FCM**: not offered by either provider.
- **One alert per day per subscription**: simpler, but misses a second good window on the same day.
