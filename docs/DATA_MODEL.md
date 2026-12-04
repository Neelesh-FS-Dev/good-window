# Data model

PostgreSQL 16 is the system of record. The authoritative definition is `api/internal/store/migrations/*.sql`. This page explains it.

```mermaid
erDiagram
  users ||--o{ refresh_tokens : has
  users ||--|| user_preferences : has
  users ||--o{ activity_settings : has
  users ||--o{ locations : saves
  users ||--o{ push_devices : registers
  users ||--o{ alert_subscriptions : creates
  locations ||--o{ alert_subscriptions : watched_by
  alert_subscriptions ||--o{ alert_deliveries : produced

  users {
    uuid id PK
    timestamptz created_at
    timestamptz deleted_at
  }
  refresh_tokens {
    uuid id PK
    uuid user_id FK
    uuid family_id
    bytea token_hash UK
    timestamptz expires_at
    timestamptz used_at
    timestamptz revoked_at
    timestamptz created_at
  }
  user_preferences {
    uuid user_id PK
    text units
    bool quiet_enabled
    time quiet_start
    time quiet_end
    text timezone
    timestamptz updated_at
  }
  activity_settings {
    uuid user_id PK
    text activity PK
    bool enabled
    text tolerance
  }
  locations {
    uuid id PK
    uuid user_id FK
    text label
    numeric lat "scale 4"
    numeric lon "scale 4"
    text display_name
    text timezone
    int position
    timestamptz last_viewed_at
    timestamptz created_at
  }
  push_devices {
    uuid id PK
    uuid user_id FK
    text platform
    text push_token UK
    timestamptz created_at
    timestamptz last_seen_at
  }
  alert_subscriptions {
    uuid id PK
    uuid user_id FK
    uuid location_id FK
    text activity
    int min_score
    int min_hours
    bool enabled
    timestamptz created_at
  }
  alert_deliveries {
    uuid id PK
    uuid subscription_id FK
    timestamptz window_start
    timestamptz window_end
    int window_score
    text scoring_version
    timestamptz sent_at
  }
```

## Decisions

- **Deletion**: `users` rows are hard-deleted with `ON DELETE CASCADE` from every child table. `DELETE /v1/me` removes everything in one transaction. `deleted_at` exists only for auditing failed deletions and is not used by reads.
- **Location precision**: `numeric(7,4)` (about 11 m). The forecast cache rounds to 2 decimal places.
- **Times**: every timestamp is `timestamptz` (UTC). Quiet hours are stored as local `time` values with the user's IANA time zone. Local rendering happens in the app.
- **Ordering**: `locations.position` is contiguous from 0. The reorder endpoint replaces the whole set in one transaction.
- **Limits**: 20 locations per user (enforced in `service`, returns 422). 50 alert subscriptions per user. 10 push devices per user.
- **Tokens**: refresh tokens are stored only as SHA-256 hashes. `family_id` ties rotated tokens together for reuse detection. Expired and revoked rows are pruned by the worker after 30 days.
- **Push tokens**: stored as given by APNs and FCM so the worker can send. Access to this table is restricted to the worker role. Export returns a masked token.
- **Dedup**: `alert_deliveries` has `UNIQUE (subscription_id, window_start)`. Overlap checks are in `service` (see SCORING.md §10).
- **Scoring version**: forecasts are not stored. Each response carries `scoring_version`. Alert deliveries record `window_score` (mean) and `scoring_version`, so a notification can be traced to the rules that produced it.

## Migrations

Migrations are SQL files named `NNNN_description.up.sql` embedded in the binary and applied in order at API start-up (with an advisory lock so only one instance migrates). `001_init.up.sql` is the first version.
