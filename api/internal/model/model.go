// Package model holds provider-neutral forecast types. Adapters map vendor
// payloads into these; scoring and caching depend only on these.
package model

import "time"

// HourForecast is one forecast hour in the location's time zone.
type HourForecast struct {
	Time          time.Time `json:"time"`
	Missing       bool      `json:"missing"` // provider omitted a required value; numeric fields are zero
	TempC         float64   `json:"temp_c"`
	ApparentC     float64   `json:"apparent_c"`
	PrecipProbPct float64   `json:"precip_prob_pct"`
	PrecipMM      float64   `json:"precip_mm"`
	WindKmh       float64   `json:"wind_kmh"`
	GustKmh       float64   `json:"gust_kmh"`
	UVIndex       float64   `json:"uv_index"`
	WeatherCode   int       `json:"weather_code"`
	IsDay         bool      `json:"is_day"`
	Sunrise       time.Time `json:"sunrise"`
	Sunset        time.Time `json:"sunset"`
}

// Forecast is a normalized forecast for one coordinate.
type Forecast struct {
	Provider  string         `json:"provider"`
	Timezone  string         `json:"timezone"`
	FetchedAt time.Time      `json:"fetched_at"`
	Hours     []HourForecast `json:"hours"`
}

// AirQualityHour is one hour of European AQI. EAQI is nil when the source has no value.
type AirQualityHour struct {
	Time time.Time `json:"time"`
	EAQI *float64  `json:"eaqi"`
}

// AirQuality is a normalized air-quality series for one coordinate.
type AirQuality struct {
	Provider  string           `json:"provider"`
	FetchedAt time.Time        `json:"fetched_at"`
	Hours     []AirQualityHour `json:"hours"`
}

// GeocodeResult is one place-search match.
type GeocodeResult struct {
	Name      string  `json:"name"`
	Admin1    string  `json:"admin1"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
}
