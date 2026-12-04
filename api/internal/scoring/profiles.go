package scoring

// Constants transcribed from docs/SCORING.md v1.0.0. Do not edit a number
// here without editing the spec and bumping Version.

type point struct{ x, y float64 }

// curve is a piecewise-linear map from a value to a 0–100 sub-score.
// Points have ascending x and are clamped at both ends.
type curve []point

// at evaluates the curve at x. Each x coordinate is multiplied by scale,
// which is the tolerance multiplier for tolerance-scaled curves and 1 otherwise.
func (c curve) at(x, scale float64) float64 {
	n := len(c)
	if x <= c[0].x*scale {
		return c[0].y
	}
	if x >= c[n-1].x*scale {
		return c[n-1].y
	}
	for i := 1; i < n; i++ {
		x0, x1 := c[i-1].x*scale, c[i].x*scale
		if x <= x1 {
			y0, y1 := c[i-1].y, c[i].y
			t := (x - x0) / (x1 - x0)
			return y0 + t*(y1-y0)
		}
	}
	return c[n-1].y
}

type weights struct {
	temperature, precipitation, wind, uv, airQuality, daylight float64
}

type profile struct {
	temperature   curve
	precipitation curve // tolerance-scaled
	wind          curve // tolerance-scaled
	uv            curve
	airQuality    curve // tolerance-scaled
	nightDaylight int
	weights       weights
}

// profiles: docs/SCORING.md §3 and §4.
var profiles = map[Activity]profile{
	Walk: {
		temperature:   curve{{-5, 0}, {5, 100}, {22, 100}, {34, 0}},
		precipitation: curve{{0, 100}, {20, 100}, {60, 0}},
		wind:          curve{{0, 100}, {15, 100}, {40, 0}},
		uv:            curve{{0, 100}, {3, 100}, {8, 50}, {11, 0}},
		airQuality:    curve{{0, 100}, {20, 100}, {60, 40}, {100, 0}},
		nightDaylight: 60,
		weights:       weights{temperature: 0.25, precipitation: 0.30, wind: 0.20, uv: 0.05, airQuality: 0.15, daylight: 0.05},
	},
	Run: {
		temperature:   curve{{-5, 0}, {3, 100}, {18, 100}, {30, 0}},
		precipitation: curve{{0, 100}, {15, 100}, {50, 0}},
		wind:          curve{{0, 100}, {18, 100}, {40, 0}},
		uv:            curve{{0, 100}, {3, 100}, {7, 50}, {10, 0}},
		airQuality:    curve{{0, 100}, {20, 100}, {50, 40}, {80, 0}},
		nightDaylight: 70,
		weights:       weights{temperature: 0.25, precipitation: 0.25, wind: 0.15, uv: 0.05, airQuality: 0.25, daylight: 0.05},
	},
	Cycle: {
		temperature:   curve{{-3, 0}, {6, 100}, {24, 100}, {33, 0}},
		precipitation: curve{{0, 100}, {15, 100}, {45, 0}},
		wind:          curve{{0, 100}, {15, 100}, {35, 0}},
		uv:            curve{{0, 100}, {3, 100}, {7, 50}, {10, 0}},
		airQuality:    curve{{0, 100}, {20, 100}, {50, 40}, {80, 0}},
		nightDaylight: 30,
		weights:       weights{temperature: 0.20, precipitation: 0.25, wind: 0.25, uv: 0.05, airQuality: 0.15, daylight: 0.10},
	},
	Dining: {
		temperature:   curve{{4, 0}, {16, 100}, {27, 100}, {36, 0}},
		precipitation: curve{{0, 100}, {10, 100}, {35, 0}},
		wind:          curve{{0, 100}, {20, 100}, {35, 0}},
		uv:            curve{{0, 100}, {5, 100}, {9, 40}, {11, 0}},
		airQuality:    curve{{0, 100}, {40, 100}, {80, 40}, {100, 0}},
		nightDaylight: 100,
		weights:       weights{temperature: 0.30, precipitation: 0.30, wind: 0.20, uv: 0.10, airQuality: 0.10, daylight: 0.00},
	},
}

// capRule is a hard safety cap (docs/SCORING.md §5). Caps ignore tolerance.
type capRule struct {
	cap     int
	reason  string
	applies func(in Input, act Activity) bool
}

func isSnowOrIce(code int) bool {
	switch code {
	case 56, 57, 66, 67, 85, 86:
		return true
	}
	return code >= 71 && code <= 77
}

func isFog(code int) bool { return code == 45 || code == 48 }

func isThunder(code int) bool { return code == 95 || code == 96 || code == 99 }

// capRules are listed in spec order. The rain and air bands are mutually
// exclusive by construction.
var capRules = []capRule{
	{0, ReasonThunderstorm, func(in Input, _ Activity) bool { return isThunder(in.WeatherCode) }},
	{20, ReasonStrongGusts, func(in Input, _ Activity) bool { return in.GustKmh >= 60 }},
	{20, ReasonHeavyRain, func(in Input, _ Activity) bool { return in.PrecipMM >= 1.0 }},
	{45, ReasonLightRain, func(in Input, _ Activity) bool { return in.PrecipMM >= 0.2 && in.PrecipMM < 1.0 }},
	{25, ReasonSnowOrIce, func(in Input, _ Activity) bool { return isSnowOrIce(in.WeatherCode) }},
	{50, ReasonFog, func(in Input, act Activity) bool {
		return isFog(in.WeatherCode) && (act == Run || act == Cycle)
	}},
	{20, ReasonExtremeHeat, func(in Input, _ Activity) bool { return in.ApparentC >= 38 }},
	{30, ReasonPoorAir, func(in Input, _ Activity) bool {
		return in.AQIEU != nil && *in.AQIEU >= 80 && *in.AQIEU < 100
	}},
	{10, ReasonVeryPoorAir, func(in Input, _ Activity) bool {
		return in.AQIEU != nil && *in.AQIEU >= 100
	}},
}
