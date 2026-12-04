package openmeteo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"goodwind/api/internal/provider"
)

// Compile-time proof that the adapters satisfy the provider interfaces.
var (
	_ provider.ForecastProvider   = (*Forecast)(nil)
	_ provider.AirQualityProvider = (*AirQuality)(nil)
	_ provider.Geocoder           = (*Geocoder)(nil)
)

const forecastFixture = `{
  "timezone": "Asia/Kolkata",
  "hourly": {
    "time": ["2026-12-04T17:00", "2026-12-04T18:00", "2026-12-04T19:00"],
    "temperature_2m": [22.1, 21.0, null],
    "apparent_temperature": [21.5, 20.2, 18.0],
    "precipitation_probability": [10, 5, 80],
    "precipitation": [0.0, 0.0, 0.4],
    "wind_speed_10m": [8.0, 9.0, 12.0],
    "wind_gusts_10m": [14.0, 15.0, 22.0],
    "uv_index": [1.2, 0.5, 0.0],
    "weather_code": [1, 2, 61],
    "is_day": [1, 1, 0]
  },
  "daily": {
    "time": ["2026-12-04"],
    "sunrise": ["2026-12-04T06:40"],
    "sunset": ["2026-12-04T17:55"]
  }
}`

const airFixture = `{
  "timezone": "Asia/Kolkata",
  "hourly": {
    "time": ["2026-12-04T18:00", "2026-12-04T19:00"],
    "european_aqi": [34, null]
  }
}`

// newServer serves the fixtures and counts forecast calls.
func newServer(t *testing.T, forecastStatus int, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/forecast", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if forecastStatus != 200 {
			w.WriteHeader(forecastStatus)
			return
		}
		_, _ = w.Write([]byte(forecastFixture))
	})
	mux.HandleFunc("/air", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(airFixture))
	})
	mux.HandleFunc("/geo", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") == "nowhere" {
			_, _ = w.Write([]byte(`{"generationtime_ms":0.1}`)) // no results key
			return
		}
		_, _ = w.Write([]byte(`{"results":[{"name":"Pune","admin1":"Maharashtra","country":"India","latitude":18.52,"longitude":73.86,"timezone":"Asia/Kolkata"}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func testConfig(srv *httptest.Server, key string) Config {
	return Config{
		ForecastURL:  srv.URL + "/forecast",
		AirURL:       srv.URL + "/air",
		GeocodingURL: srv.URL + "/geo",
		APIKey:       key,
		HTTP:         srv.Client(),
		Policy: provider.Policy{
			Timeout:       2 * time.Second,
			MaxAttempts:   3,
			BaseBackoff:   time.Millisecond,
			MaxBackoff:    2 * time.Millisecond,
			FailureThresh: 2,
			OpenFor:       time.Hour,
		},
	}
}

func TestForecastMapsPayload(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, 200, &calls)
	fc, _, _ := New(testConfig(srv, ""))

	got, err := fc.Forecast(context.Background(), 18.52, 73.86)
	if err != nil {
		t.Fatalf("Forecast: %v", err)
	}
	if got.Provider != Name || got.Timezone != "Asia/Kolkata" {
		t.Fatalf("provider/timezone = %q/%q", got.Provider, got.Timezone)
	}
	if len(got.Hours) != 3 {
		t.Fatalf("hours = %d, want 3", len(got.Hours))
	}
	h := got.Hours[1]
	if h.ApparentC != 20.2 || h.TempC != 21.0 || h.PrecipProbPct != 5 || h.WindKmh != 9 || h.GustKmh != 15 {
		t.Errorf("hour values wrong: %+v", h)
	}
	if h.WeatherCode != 2 || !h.IsDay || h.Missing {
		t.Errorf("hour flags wrong: %+v", h)
	}
	if h.Sunset.Hour() != 17 || h.Sunset.Minute() != 55 || h.Sunset.Location().String() != "Asia/Kolkata" {
		t.Errorf("sunset = %v, want 17:55 Asia/Kolkata", h.Sunset)
	}
	// Night hour, and a hour with a null temperature becomes Missing.
	if got.Hours[2].IsDay || !got.Hours[2].Missing {
		t.Errorf("hour 2 should be missing and not day: %+v", got.Hours[2])
	}
}

func TestAirQualityKeepsNullAsNil(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, 200, &calls)
	_, aq, _ := New(testConfig(srv, ""))
	got, err := aq.AirQuality(context.Background(), 18.52, 73.86)
	if err != nil {
		t.Fatalf("AirQuality: %v", err)
	}
	if len(got.Hours) != 2 || got.Hours[0].EAQI == nil || *got.Hours[0].EAQI != 34 {
		t.Fatalf("first hour EAQI wrong: %+v", got.Hours)
	}
	if got.Hours[1].EAQI != nil {
		t.Fatal("null EAQI should map to nil")
	}
}

func TestGeocodeEmptyIsNotAnError(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, 200, &calls)
	_, _, g := New(testConfig(srv, ""))
	res, err := g.Search(context.Background(), "nowhere", 5)
	if err != nil || len(res) != 0 {
		t.Fatalf("Search(nowhere) = %v, %v; want empty, nil", res, err)
	}
	res, err = g.Search(context.Background(), "pune", 5)
	if err != nil || len(res) != 1 || res[0].Timezone != "Asia/Kolkata" {
		t.Fatalf("Search(pune) = %+v, %v", res, err)
	}
}

func TestRetriesTransientThenBreakerOpens(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, http.StatusInternalServerError, &calls)
	fc, _, _ := New(testConfig(srv, ""))

	_, err := fc.Forecast(context.Background(), 1, 1)
	if !errors.Is(err, provider.ErrTransient) {
		t.Fatalf("err = %v, want transient", err)
	}
	if n := calls.Load(); n != 3 {
		t.Fatalf("attempts = %d, want 3 (MaxAttempts)", n)
	}

	// Second call exhausts failures and opens the breaker (threshold 2).
	_, _ = fc.Forecast(context.Background(), 1, 1)
	before := calls.Load()
	_, err = fc.Forecast(context.Background(), 1, 1)
	if !errors.Is(err, provider.ErrBreakerOpen) {
		t.Fatalf("err = %v, want breaker open", err)
	}
	if calls.Load() != before {
		t.Fatal("open breaker still called upstream")
	}
}

func TestPermanentErrorDoesNotRetry(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, http.StatusBadRequest, &calls)
	fc, _, _ := New(testConfig(srv, ""))
	_, err := fc.Forecast(context.Background(), 1, 1)
	if !errors.Is(err, provider.ErrPermanent) {
		t.Fatalf("err = %v, want permanent", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("permanent error retried: %d calls", calls.Load())
	}
}

func TestAPIKeyNeverAppearsInErrors(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, http.StatusBadRequest, &calls)
	fc, _, _ := New(testConfig(srv, "SECRET-KEY-123"))
	_, err := fc.Forecast(context.Background(), 1, 1)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "apikey") {
		t.Fatalf("error leaks key: %v", err)
	}
}

func TestContextCancelDoesNotTripBreaker(t *testing.T) {
	var calls atomic.Int32
	srv := newServer(t, http.StatusInternalServerError, &calls)
	fc, _, _ := New(testConfig(srv, ""))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := fc.Forecast(ctx, 1, 1)
	if err == nil {
		t.Fatal("expected error from canceled context")
	}
	if fc.Guard().Open() {
		t.Fatal("caller cancellation opened the breaker")
	}
}
