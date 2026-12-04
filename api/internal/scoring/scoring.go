// Package scoring implements the hourly score defined in docs/SCORING.md.
//
// The package is pure: no I/O, no clock, no randomness. Every constant that
// changes a result lives in profiles.go and must match the spec. Changing a
// number here requires bumping Version.
package scoring

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// Version is the scoring specification version (docs/SCORING.md).
const Version = "1.0.0"

// Activity is one of the supported outdoor activities.
type Activity string

const (
	Walk   Activity = "walk"
	Run    Activity = "run"
	Cycle  Activity = "cycle"
	Dining Activity = "dining"
)

// Activities lists every supported activity in a stable order.
var Activities = []Activity{Walk, Run, Cycle, Dining}

// Tolerance scales the wind, precipitation chance and air-quality curves.
type Tolerance string

const (
	Strict   Tolerance = "strict"
	Standard Tolerance = "standard"
	Relaxed  Tolerance = "relaxed"
)

// Multiplier returns the x-axis scale for tolerance-scaled curves.
func (t Tolerance) Multiplier() (float64, error) {
	switch t {
	case Strict:
		return 0.8, nil
	case Standard:
		return 1.0, nil
	case Relaxed:
		return 1.25, nil
	}
	return 0, fmt.Errorf("%w: %q", ErrUnknownTolerance, t)
}

var (
	ErrUnknownActivity  = errors.New("unknown activity")
	ErrUnknownTolerance = errors.New("unknown tolerance")
)

// Input is one forecast hour, already normalized. AQIEU is nil when air
// quality is unavailable.
type Input struct {
	ApparentC     float64
	PrecipProbPct float64
	PrecipMM      float64
	WindKmh       float64
	GustKmh       float64
	UVIndex       float64
	WeatherCode   int
	IsDay         bool
	AQIEU         *float64
}

// Factors holds the 0–100 sub-scores. AirQuality is nil when unavailable.
type Factors struct {
	Temperature   int  `json:"temperature"`
	Precipitation int  `json:"precipitation"`
	Wind          int  `json:"wind"`
	UV            int  `json:"uv"`
	AirQuality    *int `json:"air_quality"`
	Daylight      int  `json:"daylight"`
}

// Reason explains a cap or a missing-data condition.
type Reason struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// Rating is the banded label shown next to every score (never color alone).
type Rating string

const (
	RatingGreat Rating = "great"
	RatingGood  Rating = "good"
	RatingFair  Rating = "fair"
	RatingPoor  Rating = "poor"
	RatingAvoid Rating = "avoid"
)

// RatingFor maps a score to its band (docs/SCORING.md §8).
func RatingFor(score int) Rating {
	switch {
	case score >= 80:
		return RatingGreat
	case score >= 60:
		return RatingGood
	case score >= 40:
		return RatingFair
	case score >= 20:
		return RatingPoor
	default:
		return RatingAvoid
	}
}

// Result is the full explanation of one hour's score.
type Result struct {
	Version  string   `json:"-"`
	Score    *int     `json:"score"`
	Rating   *Rating  `json:"rating"`
	Partial  bool     `json:"partial"`
	Factors  Factors  `json:"factors"`
	Reasons  []Reason `json:"reasons"`
	Limiting []string `json:"-"`
}

// Reason codes. The API schema enumerates these; keep them in sync.
const (
	ReasonThunderstorm   = "thunderstorm"
	ReasonStrongGusts    = "strong_gusts"
	ReasonHeavyRain      = "heavy_rain"
	ReasonLightRain      = "light_rain"
	ReasonSnowOrIce      = "snow_or_ice"
	ReasonFog            = "fog"
	ReasonExtremeHeat    = "extreme_heat"
	ReasonPoorAir        = "poor_air"
	ReasonVeryPoorAir    = "very_poor_air"
	ReasonAirUnavailable = "air_quality_unavailable"
	ReasonDataMissing    = "data_missing"
)

// Score computes the hourly result for an activity and tolerance.
//
// Invalid activity or tolerance returns an error. Missing required numeric
// inputs (NaN or Inf) return a result with Score nil and reason data_missing.
func Score(in Input, act Activity, tol Tolerance) (Result, error) {
	profile, ok := profiles[act]
	if !ok {
		return Result{}, fmt.Errorf("%w: %q", ErrUnknownActivity, act)
	}
	m, err := tol.Multiplier()
	if err != nil {
		return Result{}, err
	}
	if !finite(in.ApparentC, in.PrecipProbPct, in.PrecipMM, in.WindKmh, in.GustKmh, in.UVIndex) ||
		(in.AQIEU != nil && !finite(*in.AQIEU)) {
		return Result{Version: Version, Reasons: []Reason{{ReasonDataMissing, labelFor(ReasonDataMissing)}}}, nil
	}

	var f Factors
	f.Temperature = clampRound(profile.temperature.at(in.ApparentC, 1))
	f.Precipitation = clampRound(profile.precipitation.at(in.PrecipProbPct, m))
	f.Wind = clampRound(profile.wind.at(in.WindKmh, m))
	f.UV = clampRound(profile.uv.at(in.UVIndex, 1))
	if in.IsDay {
		f.Daylight = 100
	} else {
		f.Daylight = profile.nightDaylight
	}

	w := profile.weights
	raw := float64(f.Temperature)*w.temperature + float64(f.Precipitation)*w.precipitation +
		float64(f.Wind)*w.wind + float64(f.UV)*w.uv + float64(f.Daylight)*w.daylight
	total := w.temperature + w.precipitation + w.wind + w.uv + w.daylight

	var reasons []Reason
	partial := false
	if in.AQIEU != nil {
		aq := clampRound(profile.airQuality.at(*in.AQIEU, m))
		f.AirQuality = &aq
		raw += float64(aq) * w.airQuality
		total += w.airQuality
	} else {
		partial = true
		reasons = append(reasons, Reason{ReasonAirUnavailable, labelFor(ReasonAirUnavailable)})
	}

	score := clampRound(raw / total)

	// Caps are applied after weighting. Lowest cap wins. Caps ignore tolerance.
	type capHit struct {
		cap    int
		reason string
	}
	var hits []capHit
	for _, c := range capRules {
		if c.applies(in, act) {
			hits = append(hits, capHit{c.cap, c.reason})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].cap < hits[j].cap })
	for _, h := range hits {
		if score > h.cap {
			score = h.cap
		}
		reasons = append(reasons, Reason{h.reason, labelFor(h.reason)})
	}

	rating := RatingFor(score)
	return Result{
		Version:  Version,
		Score:    &score,
		Rating:   &rating,
		Partial:  partial,
		Factors:  f,
		Reasons:  reasons,
		Limiting: limiting(f),
	}, nil
}

// limiting returns the factor names whose sub-score is below 60, lowest first.
// The explanation text uses this list to name the main limit.
func limiting(f Factors) []string {
	type entry struct {
		name  string
		score int
	}
	entries := []entry{
		{"temperature", f.Temperature},
		{"precipitation", f.Precipitation},
		{"wind", f.Wind},
		{"uv", f.UV},
		{"daylight", f.Daylight},
	}
	if f.AirQuality != nil {
		entries = append(entries, entry{"air_quality", *f.AirQuality})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].score < entries[j].score })
	var out []string
	for _, e := range entries {
		if e.score < 60 {
			out = append(out, e.name)
		}
	}
	return out
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func clampRound(v float64) int {
	r := math.Round(v)
	if r < 0 {
		return 0
	}
	if r > 100 {
		return 100
	}
	return int(r)
}

func labelFor(code string) string {
	switch code {
	case ReasonThunderstorm:
		return "Thunderstorm expected"
	case ReasonStrongGusts:
		return "Strong gusts"
	case ReasonHeavyRain:
		return "Heavy rain"
	case ReasonLightRain:
		return "Light rain"
	case ReasonSnowOrIce:
		return "Snow or freezing rain"
	case ReasonFog:
		return "Fog reduces visibility"
	case ReasonExtremeHeat:
		return "Dangerous heat"
	case ReasonPoorAir:
		return "Poor air quality"
	case ReasonVeryPoorAir:
		return "Very poor air quality"
	case ReasonAirUnavailable:
		return "Air quality unavailable"
	case ReasonDataMissing:
		return "Not enough data for this hour"
	}
	return code
}
