// Package config reads and validates environment variables. The process
// refuses to start with an invalid configuration (fail fast).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the full runtime configuration for api and worker.
type Config struct {
	Env               string // development | production
	HTTPAddr          string
	MetricsAddr       string
	WorkerMetricsAddr string
	DatabaseURL       string
	RedisURL          string
	JWTSigningKey     []byte
	JWTPreviousKeys   [][]byte // accepted for verification during key rotation
	CORSOrigins       []string
	TrustProxyHeader  bool // use X-Forwarded-For for rate limiting (only behind a trusted proxy)

	OpenMeteoForecastURL string
	OpenMeteoAirURL      string
	OpenMeteoGeocodeURL  string
	OpenMeteoAPIKey      string
	ProviderTimeout      time.Duration

	PushDryRun   bool // log pushes instead of sending (development)
	APNsKeyID    string
	APNsTeamID   string
	APNsBundleID string
	APNsKeyPath  string // path to the .p8 key
	APNsProd     bool
	FCMProjectID string
	FCMCredsPath string // path to a service-account JSON file

	SentryDSN    string
	OTLPEndpoint string
	LogLevel     string
	ServiceName  string
	WorkerTick   time.Duration
}

// Load reads the environment and validates it.
func Load() (Config, error) {
	var errs []error
	str := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	boolean := func(key string, def bool) bool {
		v := os.Getenv(key)
		if v == "" {
			return def
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
		}
		return b
	}
	duration := func(key string, def time.Duration) time.Duration {
		v := os.Getenv(key)
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
		}
		return d
	}

	c := Config{
		Env:               str("ENV", "development"),
		HTTPAddr:          str("HTTP_ADDR", ":8080"),
		MetricsAddr:       str("METRICS_ADDR", ":9090"),
		WorkerMetricsAddr: str("WORKER_METRICS_ADDR", ":9091"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		RedisURL:          os.Getenv("REDIS_URL"),
		LogLevel:          str("LOG_LEVEL", "info"),
		ServiceName:       str("SERVICE_NAME", "goodwind"),
		SentryDSN:         os.Getenv("SENTRY_DSN"),
		OTLPEndpoint:      os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),

		OpenMeteoForecastURL: str("OPEN_METEO_FORECAST_URL", "https://api.open-meteo.com/v1/forecast"),
		OpenMeteoAirURL:      str("OPEN_METEO_AIR_URL", "https://air-quality-api.open-meteo.com/v1/air-quality"),
		OpenMeteoGeocodeURL:  str("OPEN_METEO_GEOCODING_URL", "https://geocoding-api.open-meteo.com/v1/search"),
		OpenMeteoAPIKey:      os.Getenv("OPEN_METEO_API_KEY"),
		ProviderTimeout:      duration("PROVIDER_TIMEOUT", 3*time.Second),

		PushDryRun:   boolean("PUSH_DRY_RUN", false),
		APNsKeyID:    os.Getenv("APNS_KEY_ID"),
		APNsTeamID:   os.Getenv("APNS_TEAM_ID"),
		APNsBundleID: os.Getenv("APNS_BUNDLE_ID"),
		APNsKeyPath:  os.Getenv("APNS_KEY_PATH"),
		APNsProd:     boolean("APNS_PRODUCTION", false),
		FCMProjectID: os.Getenv("FCM_PROJECT_ID"),
		FCMCredsPath: os.Getenv("FCM_SERVICE_ACCOUNT_PATH"),

		TrustProxyHeader: boolean("TRUST_PROXY_HEADERS", false),
		WorkerTick:       duration("WORKER_TICK", 15*time.Minute),
	}

	if origins := os.Getenv("CORS_ALLOWED_ORIGINS"); origins != "" {
		for _, o := range strings.Split(origins, ",") {
			if o = strings.TrimSpace(o); o != "" {
				c.CORSOrigins = append(c.CORSOrigins, o)
			}
		}
	}

	if k := os.Getenv("JWT_SIGNING_KEY"); len(k) >= 32 {
		c.JWTSigningKey = []byte(k)
	} else {
		errs = append(errs, errors.New("JWT_SIGNING_KEY must be set and at least 32 bytes"))
	}
	if prev := os.Getenv("JWT_SIGNING_KEY_PREVIOUS"); prev != "" {
		if len(prev) < 32 {
			errs = append(errs, errors.New("JWT_SIGNING_KEY_PREVIOUS must be at least 32 bytes"))
		} else {
			c.JWTPreviousKeys = [][]byte{[]byte(prev)}
		}
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.RedisURL == "" {
		errs = append(errs, errors.New("REDIS_URL is required"))
	}
	if c.Env != "development" && c.Env != "production" {
		errs = append(errs, fmt.Errorf("ENV must be development or production, got %q", c.Env))
	}
	if c.ProviderTimeout <= 0 || c.ProviderTimeout > 10*time.Second {
		errs = append(errs, errors.New("PROVIDER_TIMEOUT must be in (0s, 10s]"))
	}
	if c.WorkerTick < time.Minute {
		errs = append(errs, errors.New("WORKER_TICK must be at least 1m"))
	}

	// Production must have real push credentials or an explicit dry run.
	if c.Env == "production" && !c.PushDryRun {
		if c.APNsKeyPath == "" && c.FCMCredsPath == "" {
			errs = append(errs, errors.New("production needs APNS_KEY_PATH or FCM_SERVICE_ACCOUNT_PATH, or PUSH_DRY_RUN=true"))
		}
	}
	if c.Env == "production" && c.OpenMeteoAPIKey == "" {
		errs = append(errs, errors.New("production needs OPEN_METEO_API_KEY (commercial plan, see docs/PROVIDERS.md)"))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return c, nil
}
