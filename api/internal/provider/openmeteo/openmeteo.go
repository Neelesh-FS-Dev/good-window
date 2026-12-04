// Package openmeteo adapts the Open-Meteo forecast, air-quality and geocoding
// APIs to the provider interfaces. Licensing: docs/PROVIDERS.md.
package openmeteo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"goodwind/api/internal/model"
	"goodwind/api/internal/provider"
)

const (
	// Name is the provider identifier stored in caches and returned to clients.
	Name = "open-meteo"

	forecastHourly  = "temperature_2m,apparent_temperature,precipitation_probability,precipitation,wind_speed_10m,wind_gusts_10m,uv_index,weather_code,is_day"
	forecastDaily   = "sunrise,sunset"
	localTimeLayout = "2006-01-02T15:04"
	maxBodyBytes    = 4 << 20
)

// Config holds endpoints and the optional commercial key. The key is sent as a
// query parameter and is never included in returned errors or logs.
type Config struct {
	ForecastURL  string
	AirURL       string
	GeocodingURL string
	APIKey       string
	HTTP         *http.Client
	Policy       provider.Policy
	// Observe receives every guarded call's outcome (metrics). May be nil.
	Observe func(provider, op, outcome string, d time.Duration)
}

// Forecast implements provider.ForecastProvider.
type Forecast struct {
	cfg   Config
	guard *provider.Guard
}

// AirQuality implements provider.AirQualityProvider.
type AirQuality struct {
	cfg   Config
	guard *provider.Guard
}

// Geocoder implements provider.Geocoder.
type Geocoder struct {
	cfg   Config
	guard *provider.Guard
}

// New returns the three adapters sharing one Config. Each has its own breaker.
func New(cfg Config) (*Forecast, *AirQuality, *Geocoder) {
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: cfg.Policy.Timeout * 3}
	}
	guard := func(name string) *provider.Guard {
		g := provider.NewGuard(name, cfg.Policy)
		g.Observe = cfg.Observe
		return g
	}
	return &Forecast{cfg, guard(Name + ":forecast")},
		&AirQuality{cfg, guard(Name + ":air")},
		&Geocoder{cfg, guard(Name + ":geocode")}
}

func (f *Forecast) Name() string   { return Name }
func (a *AirQuality) Name() string { return Name }
func (g *Geocoder) Name() string   { return Name }

// Guard exposes the breaker so the readiness check can report it.
func (f *Forecast) Guard() *provider.Guard { return f.guard }

// ---- forecast -------------------------------------------------------------

type forecastResponse struct {
	Timezone string `json:"timezone"`
	Hourly   struct {
		Time                []string   `json:"time"`
		Temperature         []*float64 `json:"temperature_2m"`
		ApparentTemperature []*float64 `json:"apparent_temperature"`
		PrecipitationProb   []*float64 `json:"precipitation_probability"`
		Precipitation       []*float64 `json:"precipitation"`
		WindSpeed           []*float64 `json:"wind_speed_10m"`
		WindGusts           []*float64 `json:"wind_gusts_10m"`
		UVIndex             []*float64 `json:"uv_index"`
		WeatherCode         []*float64 `json:"weather_code"`
		IsDay               []*float64 `json:"is_day"`
	} `json:"hourly"`
	Daily struct {
		Time    []string `json:"time"`
		Sunrise []string `json:"sunrise"`
		Sunset  []string `json:"sunset"`
	} `json:"daily"`
}

// ForecastFor fetches a forecast for the coordinate. The method name matches the interface.
func (f *Forecast) Forecast(ctx context.Context, lat, lon float64) (model.Forecast, error) {
	return provider.Do(ctx, f.guard, "forecast", func(ctx context.Context) (model.Forecast, error) {
		q := baseQuery(f.cfg, lat, lon)
		q.Set("hourly", forecastHourly)
		q.Set("daily", forecastDaily)
		q.Set("timezone", "auto")
		q.Set("forecast_days", "3")
		var raw forecastResponse
		if err := getJSON(ctx, f.cfg, f.cfg.ForecastURL, q, &raw); err != nil {
			return model.Forecast{}, err
		}
		return mapForecast(raw, time.Now())
	})
}

func mapForecast(raw forecastResponse, fetchedAt time.Time) (model.Forecast, error) {
	loc, err := time.LoadLocation(raw.Timezone)
	if err != nil {
		return model.Forecast{}, fmt.Errorf("%w: unknown timezone %q", provider.ErrPermanent, raw.Timezone)
	}
	type astro struct{ rise, set time.Time }
	days := make(map[string]astro, len(raw.Daily.Time))
	for i, d := range raw.Daily.Time {
		if i >= len(raw.Daily.Sunrise) || i >= len(raw.Daily.Sunset) {
			break
		}
		rise, err1 := time.ParseInLocation(localTimeLayout, raw.Daily.Sunrise[i], loc)
		set, err2 := time.ParseInLocation(localTimeLayout, raw.Daily.Sunset[i], loc)
		if err1 == nil && err2 == nil {
			days[d] = astro{rise, set}
		}
	}

	h := raw.Hourly
	n := len(h.Time)
	hours := make([]model.HourForecast, 0, n)
	for i := 0; i < n; i++ {
		t, err := time.ParseInLocation(localTimeLayout, h.Time[i], loc)
		if err != nil {
			return model.Forecast{}, fmt.Errorf("%w: bad hour %q", provider.ErrPermanent, h.Time[i])
		}
		hf := model.HourForecast{Time: t}
		vals, ok := pick(i,
			h.ApparentTemperature, h.Temperature, h.PrecipitationProb, h.Precipitation,
			h.WindSpeed, h.WindGusts, h.UVIndex, h.WeatherCode, h.IsDay)
		if !ok {
			hf.Missing = true
		} else {
			hf.ApparentC, hf.TempC = vals[0], vals[1]
			hf.PrecipProbPct, hf.PrecipMM = vals[2], vals[3]
			hf.WindKmh, hf.GustKmh = vals[4], vals[5]
			hf.UVIndex = vals[6]
			hf.WeatherCode = int(vals[7])
			hf.IsDay = vals[8] == 1
		}
		if a, ok := days[t.Format("2006-01-02")]; ok {
			hf.Sunrise, hf.Sunset = a.rise, a.set
		}
		hours = append(hours, hf)
	}
	return model.Forecast{
		Provider:  Name,
		Timezone:  raw.Timezone,
		FetchedAt: fetchedAt.UTC(),
		Hours:     hours,
	}, nil
}

// pick reads index i from every series. ok is false if any value is absent.
func pick(i int, series ...[]*float64) ([]float64, bool) {
	out := make([]float64, len(series))
	for k, s := range series {
		if i >= len(s) || s[i] == nil {
			return nil, false
		}
		out[k] = *s[i]
	}
	return out, true
}

// ---- air quality ------------------------------------------------------------

type airResponse struct {
	Hourly struct {
		Time []string   `json:"time"`
		EAQI []*float64 `json:"european_aqi"`
	} `json:"hourly"`
	Timezone string `json:"timezone"`
}

// AirQuality fetches hourly European AQI.
func (a *AirQuality) AirQuality(ctx context.Context, lat, lon float64) (model.AirQuality, error) {
	return provider.Do(ctx, a.guard, "air_quality", func(ctx context.Context) (model.AirQuality, error) {
		q := baseQuery(a.cfg, lat, lon)
		q.Set("hourly", "european_aqi")
		q.Set("timezone", "auto")
		q.Set("forecast_days", "3")
		var raw airResponse
		if err := getJSON(ctx, a.cfg, a.cfg.AirURL, q, &raw); err != nil {
			return model.AirQuality{}, err
		}
		loc, err := time.LoadLocation(raw.Timezone)
		if err != nil {
			return model.AirQuality{}, fmt.Errorf("%w: unknown timezone", provider.ErrPermanent)
		}
		out := model.AirQuality{Provider: Name, FetchedAt: time.Now().UTC()}
		for i, s := range raw.Hourly.Time {
			t, err := time.ParseInLocation(localTimeLayout, s, loc)
			if err != nil {
				return model.AirQuality{}, fmt.Errorf("%w: bad hour %q", provider.ErrPermanent, s)
			}
			var v *float64
			if i < len(raw.Hourly.EAQI) {
				v = raw.Hourly.EAQI[i]
			}
			out.Hours = append(out.Hours, model.AirQualityHour{Time: t, EAQI: v})
		}
		return out, nil
	})
}

// ---- geocoding --------------------------------------------------------------

type geocodeResponse struct {
	Results []struct {
		Name      string  `json:"name"`
		Admin1    string  `json:"admin1"`
		Country   string  `json:"country"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Timezone  string  `json:"timezone"`
	} `json:"results"`
}

// Search finds places by name. An empty result is not an error.
func (g *Geocoder) Search(ctx context.Context, query string, limit int) ([]model.GeocodeResult, error) {
	return provider.Do(ctx, g.guard, "geocode", func(ctx context.Context) ([]model.GeocodeResult, error) {
		q := url.Values{}
		q.Set("name", query)
		q.Set("count", strconv.Itoa(limit))
		q.Set("language", "en")
		q.Set("format", "json")
		if g.cfg.APIKey != "" {
			q.Set("apikey", g.cfg.APIKey)
		}
		var raw geocodeResponse
		if err := getJSON(ctx, g.cfg, g.cfg.GeocodingURL, q, &raw); err != nil {
			return nil, err
		}
		out := make([]model.GeocodeResult, 0, len(raw.Results))
		for _, r := range raw.Results {
			out = append(out, model.GeocodeResult{
				Name: r.Name, Admin1: r.Admin1, Country: r.Country,
				Latitude: r.Latitude, Longitude: r.Longitude, Timezone: r.Timezone,
			})
		}
		return out, nil
	})
}

// ---- transport ----------------------------------------------------------------

func baseQuery(cfg Config, lat, lon float64) url.Values {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("wind_speed_unit", "kmh")
	q.Set("timeformat", "iso8601")
	if cfg.APIKey != "" {
		q.Set("apikey", cfg.APIKey)
	}
	return q
}

// getJSON performs a GET and decodes JSON. Errors never contain the URL, so the
// API key in the query string cannot leak into logs or responses.
func getJSON(ctx context.Context, cfg Config, base string, q url.Values, out any) error {
	u := base + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("%w: build request", provider.ErrPermanent)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "goodwind-api/1.0")

	resp, err := cfg.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%w: %w", provider.ErrTransient, err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes))
		return fmt.Errorf("%w: upstream status %s", provider.ErrTransient, strconv.Itoa(resp.StatusCode))
	case resp.StatusCode >= 400:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes))
		return fmt.Errorf("%w: upstream status %s", provider.ErrPermanent, strconv.Itoa(resp.StatusCode))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(out); err != nil {
		return fmt.Errorf("%w: decode: %s", provider.ErrPermanent, strings.TrimSpace(err.Error()))
	}
	return nil
}
