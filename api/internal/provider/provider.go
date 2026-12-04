// Package provider defines the upstream weather interfaces. Implementations
// live in subpackages; every call is wrapped by Guard (timeout, retry, breaker).
package provider

import (
	"context"
	"errors"

	"goodwind/api/internal/model"
)

// ForecastProvider returns hourly forecast values for a coordinate.
type ForecastProvider interface {
	Name() string
	Forecast(ctx context.Context, lat, lon float64) (model.Forecast, error)
}

// AirQualityProvider returns hourly European AQI for a coordinate.
type AirQualityProvider interface {
	Name() string
	AirQuality(ctx context.Context, lat, lon float64) (model.AirQuality, error)
}

// Geocoder searches for places by name.
type Geocoder interface {
	Name() string
	Search(ctx context.Context, query string, limit int) ([]model.GeocodeResult, error)
}

var (
	// ErrTransient marks failures worth retrying: network errors, timeouts, 429 and 5xx.
	ErrTransient = errors.New("provider transient failure")
	// ErrPermanent marks failures that retrying will not fix: 4xx other than 429, bad payloads.
	ErrPermanent = errors.New("provider permanent failure")
	// ErrBreakerOpen is returned without calling the provider while the breaker is open.
	ErrBreakerOpen = errors.New("provider circuit open")
)
