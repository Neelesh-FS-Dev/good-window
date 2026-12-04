package httpapi

import (
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
	"goodwind/api/internal/model"
	"goodwind/api/internal/scoring"
	"goodwind/api/internal/service"
)

// DTOs mirror the schemas in api/openapi/openapi.yaml. Keep them in sync.

type authTokensDTO struct {
	UserID          uuid.UUID `json:"user_id"`
	TokenType       string    `json:"token_type"`
	AccessToken     string    `json:"access_token"`
	AccessExpiresIn int       `json:"access_expires_in"`
	RefreshToken    string    `json:"refresh_token"`
}

func toAuthTokens(t service.AuthTokens) authTokensDTO {
	return authTokensDTO{
		UserID: t.UserID, TokenType: "Bearer", AccessToken: t.AccessToken,
		AccessExpiresIn: t.ExpiresIn, RefreshToken: t.RefreshToken,
	}
}

type accountDTO struct {
	UserID    uuid.UUID `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

type locationDTO struct {
	ID          uuid.UUID `json:"id"`
	Label       string    `json:"label"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	DisplayName string    `json:"display_name"`
	Timezone    string    `json:"timezone"`
	Position    int       `json:"position"`
	CreatedAt   time.Time `json:"created_at"`
}

func toLocation(l domain.Location) locationDTO {
	return locationDTO{
		ID: l.ID, Label: l.Label, Latitude: l.Latitude, Longitude: l.Longitude,
		DisplayName: l.DisplayName, Timezone: l.Timezone, Position: l.Position, CreatedAt: l.CreatedAt,
	}
}

func toLocations(ls []domain.Location) []locationDTO {
	out := make([]locationDTO, 0, len(ls))
	for _, l := range ls {
		out = append(out, toLocation(l))
	}
	return out
}

type geocodeDTO struct {
	Name      string  `json:"name"`
	Admin1    *string `json:"admin1"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
}

func toGeocode(g model.GeocodeResult) geocodeDTO {
	var admin *string
	if g.Admin1 != "" {
		a := g.Admin1
		admin = &a
	}
	return geocodeDTO{Name: g.Name, Admin1: admin, Country: g.Country, Latitude: g.Latitude, Longitude: g.Longitude, Timezone: g.Timezone}
}

type sourceDTO struct {
	ID          string `json:"id"`
	Role        string `json:"role"`
	Name        string `json:"name"`
	Attribution string `json:"attribution"`
	LicenseURL  string `json:"license_url"`
	URL         string `json:"url"`
}

type windowDTO struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Hours     int       `json:"hours"`
	MeanScore float64   `json:"mean_score"`
	Rating    string    `json:"rating"`
}

func toWindow(w scoring.Window) windowDTO {
	return windowDTO{Start: w.Start, End: w.End, Hours: w.Hours, MeanScore: w.MeanScore, Rating: string(w.Rating)}
}

type reasonDTO struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type factorsDTO struct {
	Temperature   int  `json:"temperature"`
	Precipitation int  `json:"precipitation"`
	Wind          int  `json:"wind"`
	UV            int  `json:"uv"`
	AirQuality    *int `json:"air_quality"`
	Daylight      int  `json:"daylight"`
}

type inputsDTO struct {
	ApparentC     float64  `json:"apparent_c"`
	TempC         float64  `json:"temp_c"`
	PrecipProbPct float64  `json:"precip_prob_pct"`
	PrecipMM      float64  `json:"precip_mm"`
	WindKmh       float64  `json:"wind_kmh"`
	GustKmh       float64  `json:"gust_kmh"`
	UVIndex       float64  `json:"uv_index"`
	AQIEU         *float64 `json:"aqi_eu"`
	WeatherCode   int      `json:"weather_code"`
	IsDay         bool     `json:"is_day"`
}

type hourDTO struct {
	Time    time.Time   `json:"time"`
	Score   *int        `json:"score"`
	Rating  *string     `json:"rating"`
	Partial bool        `json:"partial"`
	Reasons []reasonDTO `json:"reasons"`
	Factors *factorsDTO `json:"factors"`
	Inputs  inputsDTO   `json:"inputs"`
	Sunrise time.Time   `json:"sunrise"`
	Sunset  time.Time   `json:"sunset"`
}

func toHour(h service.HourResult) hourDTO {
	reasons := make([]reasonDTO, 0, len(h.Reasons))
	for _, r := range h.Reasons {
		reasons = append(reasons, reasonDTO{Code: r.Code, Label: r.Label})
	}
	out := hourDTO{
		Time: h.Time, Score: h.Score, Partial: h.Partial, Reasons: reasons,
		Inputs: inputsDTO{
			ApparentC: h.Inputs.ApparentC, TempC: h.Inputs.TempC,
			PrecipProbPct: h.Inputs.PrecipProbPct, PrecipMM: h.Inputs.PrecipMM,
			WindKmh: h.Inputs.WindKmh, GustKmh: h.Inputs.GustKmh, UVIndex: h.Inputs.UVIndex,
			AQIEU: h.AQI, WeatherCode: h.Inputs.WeatherCode, IsDay: h.Inputs.IsDay,
		},
		Sunrise: h.Inputs.Sunrise, Sunset: h.Inputs.Sunset,
	}
	if h.Rating != nil {
		r := string(*h.Rating)
		out.Rating = &r
	}
	if h.HasFactors {
		f := h.Factors
		out.Factors = &factorsDTO{
			Temperature: f.Temperature, Precipitation: f.Precipitation, Wind: f.Wind,
			UV: f.UV, AirQuality: f.AirQuality, Daylight: f.Daylight,
		}
	}
	return out
}

type forecastDTO struct {
	Location struct {
		ID       uuid.UUID `json:"id"`
		Label    string    `json:"label"`
		Timezone string    `json:"timezone"`
	} `json:"location"`
	Activity       string        `json:"activity"`
	GeneratedAt    time.Time     `json:"generated_at"`
	ScoringVersion string        `json:"scoring_version"`
	HorizonHours   int           `json:"horizon_hours"`
	Source         sourceInfoDTO `json:"source"`
	BestWindow     *windowDTO    `json:"best_window"`
	Summary        string        `json:"summary"`
	Windows        []windowDTO   `json:"windows"`
	Hours          []hourDTO     `json:"hours"`
}

type sourceInfoDTO struct {
	ForecastProvider    string     `json:"forecast_provider"`
	ForecastFetchedAt   time.Time  `json:"forecast_fetched_at"`
	AirQualityProvider  *string    `json:"air_quality_provider"`
	AirQualityFetchedAt *time.Time `json:"air_quality_fetched_at"`
	Attribution         []string   `json:"attribution"`
	Stale               bool       `json:"stale"`
}

func toForecast(v service.ForecastView) forecastDTO {
	var out forecastDTO
	out.Location.ID = v.Location.ID
	out.Location.Label = v.Location.Label
	out.Location.Timezone = v.Location.Timezone
	out.Activity = string(v.Activity)
	out.GeneratedAt = v.GeneratedAt
	out.ScoringVersion = v.ScoringVersion
	out.HorizonHours = service.Horizon
	out.Summary = v.Summary
	out.Source = sourceInfoDTO{
		ForecastProvider:    v.Source.ForecastProvider,
		ForecastFetchedAt:   v.Source.ForecastFetchedAt,
		AirQualityFetchedAt: v.Source.AirFetchedAt,
		Attribution:         v.Source.Attribution,
		Stale:               v.Source.Stale,
	}
	if v.Source.AirProvider != "" {
		p := v.Source.AirProvider
		out.Source.AirQualityProvider = &p
	}
	if v.Best != nil {
		w := toWindow(*v.Best)
		out.BestWindow = &w
	}
	out.Windows = make([]windowDTO, 0, len(v.Windows))
	for _, w := range v.Windows {
		out.Windows = append(out.Windows, toWindow(w))
	}
	out.Hours = make([]hourDTO, 0, len(v.Hours))
	for _, h := range v.Hours {
		out.Hours = append(out.Hours, toHour(h))
	}
	return out
}

type quietHoursDTO struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type preferencesDTO struct {
	Units      string        `json:"units"`
	QuietHours quietHoursDTO `json:"quiet_hours"`
	Timezone   string        `json:"timezone"`
}

func toPreferences(p domain.Preferences) preferencesDTO {
	return preferencesDTO{
		Units:      string(p.Units),
		QuietHours: quietHoursDTO{Enabled: p.QuietHours.Enabled, Start: p.QuietHours.Start, End: p.QuietHours.End},
		Timezone:   p.Timezone,
	}
}

type activitySettingDTO struct {
	Activity  string `json:"activity"`
	Enabled   bool   `json:"enabled"`
	Tolerance string `json:"tolerance"`
}

type activitySettingsDTO struct {
	Items []activitySettingDTO `json:"items"`
}

func toActivitySettings(items []domain.ActivitySetting) activitySettingsDTO {
	out := activitySettingsDTO{Items: make([]activitySettingDTO, 0, len(items))}
	for _, it := range items {
		out.Items = append(out.Items, activitySettingDTO{Activity: string(it.Activity), Enabled: it.Enabled, Tolerance: string(it.Tolerance)})
	}
	return out
}

type previewOutcomeDTO struct {
	Best      *windowDTO `json:"best_window"`
	GoodHours int        `json:"good_hours"`
}

func toPreviewOutcome(o service.PreviewOutcome) previewOutcomeDTO {
	out := previewOutcomeDTO{GoodHours: o.GoodHours}
	if o.Best != nil {
		w := toWindow(*o.Best)
		out.Best = &w
	}
	return out
}

type alertDTO struct {
	ID         uuid.UUID `json:"id"`
	LocationID uuid.UUID `json:"location_id"`
	Activity   string    `json:"activity"`
	MinScore   int       `json:"min_score"`
	MinHours   int       `json:"min_hours"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
}

func toAlert(a domain.AlertSubscription) alertDTO {
	return alertDTO{
		ID: a.ID, LocationID: a.LocationID, Activity: string(a.Activity),
		MinScore: a.MinScore, MinHours: a.MinHours, Enabled: a.Enabled, CreatedAt: a.CreatedAt,
	}
}

type deviceDTO struct {
	ID         uuid.UUID `json:"id"`
	Platform   string    `json:"platform"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

func toDevice(d domain.Device) deviceDTO {
	return deviceDTO{ID: d.ID, Platform: string(d.Platform), CreatedAt: d.CreatedAt, LastSeenAt: d.LastSeenAt}
}

type exportDTO struct {
	ExportedAt  time.Time           `json:"exported_at"`
	Account     accountDTO          `json:"account"`
	Preferences preferencesDTO      `json:"preferences"`
	Activities  activitySettingsDTO `json:"activities"`
	Locations   []locationDTO       `json:"locations"`
	Alerts      []alertDTO          `json:"alerts"`
	Devices     []deviceDTO         `json:"devices"`
}
