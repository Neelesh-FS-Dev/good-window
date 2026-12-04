// Package mock provides in-memory provider fakes for tests.
package mock

import (
	"context"
	"sync/atomic"
	"time"

	"goodwind/api/internal/model"
)

// Forecast is a scripted ForecastProvider.
type Forecast struct {
	Fn    func(ctx context.Context, lat, lon float64) (model.Forecast, error)
	Calls atomic.Int32
}

func (f *Forecast) Name() string { return "mock" }

func (f *Forecast) Forecast(ctx context.Context, lat, lon float64) (model.Forecast, error) {
	f.Calls.Add(1)
	if f.Fn != nil {
		return f.Fn(ctx, lat, lon)
	}
	return Hours(time.Now()), nil
}

// AirQuality is a scripted AirQualityProvider.
type AirQuality struct {
	Fn    func(ctx context.Context, lat, lon float64) (model.AirQuality, error)
	Calls atomic.Int32
}

func (a *AirQuality) Name() string { return "mock" }

func (a *AirQuality) AirQuality(ctx context.Context, lat, lon float64) (model.AirQuality, error) {
	a.Calls.Add(1)
	if a.Fn != nil {
		return a.Fn(ctx, lat, lon)
	}
	return model.AirQuality{Provider: "mock", FetchedAt: time.Now()}, nil
}

// Hours returns 48 calm hours starting at the top of start's hour, in start's zone.
func Hours(start time.Time) model.Forecast {
	h0 := time.Date(start.Year(), start.Month(), start.Day(), start.Hour(), 0, 0, 0, start.Location())
	fc := model.Forecast{Provider: "mock", Timezone: start.Location().String(), FetchedAt: time.Now().UTC()}
	for i := 0; i < 72; i++ {
		t := h0.Add(time.Duration(i) * time.Hour)
		fc.Hours = append(fc.Hours, model.HourForecast{
			Time: t, TempC: 16, ApparentC: 15, PrecipProbPct: 5, WindKmh: 8, GustKmh: 12,
			UVIndex: 2, WeatherCode: 1, IsDay: t.Hour() >= 7 && t.Hour() < 17,
		})
	}
	return fc
}

// Geocoder is a scripted Geocoder.
type Geocoder struct {
	Fn func(ctx context.Context, q string, limit int) ([]model.GeocodeResult, error)
}

func (g *Geocoder) Name() string { return "mock" }

func (g *Geocoder) Search(ctx context.Context, q string, limit int) ([]model.GeocodeResult, error) {
	if g.Fn != nil {
		return g.Fn(ctx, q, limit)
	}
	return []model.GeocodeResult{{Name: "Pune", Admin1: "Maharashtra", Country: "India", Latitude: 18.52, Longitude: 73.86, Timezone: "Asia/Kolkata"}}, nil
}
