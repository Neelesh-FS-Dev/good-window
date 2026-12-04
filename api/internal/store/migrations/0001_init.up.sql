-- Good Window schema v1. See docs/DATA_MODEL.md.

CREATE TABLE users (
    id          uuid PRIMARY KEY,
    created_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);

CREATE TABLE refresh_tokens (
    id          uuid PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family_id   uuid NOT NULL,
    token_hash  bytea NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);
CREATE INDEX refresh_tokens_expires_idx ON refresh_tokens (expires_at);

CREATE TABLE user_preferences (
    user_id       uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    units         text NOT NULL CHECK (units IN ('metric', 'imperial')),
    quiet_enabled boolean NOT NULL DEFAULT true,
    quiet_start   time NOT NULL DEFAULT '22:00',
    quiet_end     time NOT NULL DEFAULT '07:00',
    timezone      text NOT NULL,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE activity_settings (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    activity   text NOT NULL CHECK (activity IN ('walk', 'run', 'cycle', 'dining')),
    enabled    boolean NOT NULL,
    tolerance  text NOT NULL CHECK (tolerance IN ('strict', 'standard', 'relaxed')),
    PRIMARY KEY (user_id, activity)
);

CREATE TABLE locations (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    label           text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 60),
    lat             numeric(7, 4) NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lon             numeric(8, 4) NOT NULL CHECK (lon BETWEEN -180 AND 180),
    display_name    text NOT NULL DEFAULT '',
    timezone        text NOT NULL,
    position        integer NOT NULL CHECK (position >= 0),
    last_viewed_at  timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, position) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX locations_viewed_idx ON locations (last_viewed_at);

CREATE TABLE push_devices (
    id            uuid PRIMARY KEY,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    platform      text NOT NULL CHECK (platform IN ('ios', 'android')),
    push_token    text NOT NULL UNIQUE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_devices_user_idx ON push_devices (user_id);

CREATE TABLE alert_subscriptions (
    id           uuid PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    location_id  uuid NOT NULL REFERENCES locations (id) ON DELETE CASCADE,
    activity     text NOT NULL CHECK (activity IN ('walk', 'run', 'cycle', 'dining')),
    min_score    integer NOT NULL CHECK (min_score IN (50, 60, 70, 80)),
    min_hours    integer NOT NULL CHECK (min_hours BETWEEN 1 AND 4),
    enabled      boolean NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, location_id, activity)
);
CREATE INDEX alert_subscriptions_enabled_idx ON alert_subscriptions (location_id) WHERE enabled;

CREATE TABLE alert_deliveries (
    id               uuid PRIMARY KEY,
    subscription_id  uuid NOT NULL REFERENCES alert_subscriptions (id) ON DELETE CASCADE,
    window_start     timestamptz NOT NULL,
    window_end       timestamptz NOT NULL,
    window_score     numeric(5, 1) NOT NULL,
    scoring_version  text NOT NULL,
    sent_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (subscription_id, window_start)
);
CREATE INDEX alert_deliveries_sub_end_idx ON alert_deliveries (subscription_id, window_end);
