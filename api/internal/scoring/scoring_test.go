package scoring

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
)

func f64(v float64) *float64 { return &v }

// calm returns an ideal daytime hour. Tests override the fields they care about.
func calm() Input {
	return Input{
		ApparentC:     15,
		PrecipProbPct: 5,
		PrecipMM:      0,
		WindKmh:       10,
		GustKmh:       15,
		UVIndex:       2,
		WeatherCode:   1,
		IsDay:         true,
		AQIEU:         f64(15),
	}
}

func reasonCodes(r Result) []string {
	out := make([]string, 0, len(r.Reasons))
	for _, x := range r.Reasons {
		out = append(out, x.Code)
	}
	return out
}

func mustScore(t *testing.T, in Input, act Activity, tol Tolerance) Result {
	t.Helper()
	r, err := Score(in, act, tol)
	if err != nil {
		t.Fatalf("Score(%s,%s): unexpected error: %v", act, tol, err)
	}
	return r
}

func TestScoreTable(t *testing.T) {
	tests := []struct {
		name      string
		in        func() Input
		act       Activity
		tol       Tolerance
		wantScore int
		wantCodes []string // exact set, order-insensitive
		wantRate  Rating
		partial   bool
	}{
		{
			name: "ideal walk is great with no reasons",
			in:   calm, act: Walk, tol: Standard,
			wantScore: 100, wantRate: RatingGreat,
		},
		{
			// Spec edge case: rain at dawn. Light rain caps the hour even though
			// every other factor is good.
			name: "rain at dawn is capped by light rain",
			in: func() Input {
				in := calm()
				in.IsDay = false
				in.PrecipProbPct = 80
				in.PrecipMM = 0.5
				return in
			},
			act: Walk, tol: Standard,
			wantScore: 45, wantCodes: []string{ReasonLightRain}, wantRate: RatingFair,
		},
		{
			name: "heavy rain and gusts cap at the lowest applicable cap",
			in: func() Input {
				in := calm()
				in.PrecipProbPct = 95
				in.PrecipMM = 2.4
				in.GustKmh = 62
				return in
			},
			act: Cycle, tol: Standard,
			wantScore: 20, wantCodes: []string{ReasonHeavyRain, ReasonStrongGusts}, wantRate: RatingPoor,
		},
		{
			// Spec edge case: high AQI with low wind. Low wind must not hide bad air.
			name: "high AQI with low wind stays poor",
			in: func() Input {
				in := calm()
				in.AQIEU = f64(90)
				in.WindKmh = 2
				return in
			},
			act: Run, tol: Standard,
			wantScore: 30, wantCodes: []string{ReasonPoorAir}, wantRate: RatingPoor,
		},
		{
			name: "very poor air uses the 10 cap",
			in: func() Input {
				in := calm()
				in.AQIEU = f64(120)
				return in
			},
			act: Walk, tol: Standard,
			wantScore: 10, wantCodes: []string{ReasonVeryPoorAir}, wantRate: RatingAvoid,
		},
		{
			// Spec edge case: sunset in the window. Night lowers cycling more than walking.
			name: "after sunset lowers cycling via daylight factor",
			in: func() Input {
				in := calm()
				in.IsDay = false
				return in
			},
			act: Cycle, tol: Standard,
			wantScore: 93, wantRate: RatingGreat,
		},
		{
			name: "thunderstorm forces zero",
			in: func() Input {
				in := calm()
				in.WeatherCode = 95
				return in
			},
			act: Dining, tol: Relaxed,
			wantScore: 0, wantCodes: []string{ReasonThunderstorm}, wantRate: RatingAvoid,
		},
		{
			name: "fog caps run",
			in: func() Input {
				in := calm()
				in.WeatherCode = 45
				return in
			},
			act: Run, tol: Standard,
			wantScore: 50, wantCodes: []string{ReasonFog}, wantRate: RatingFair,
		},
		{
			name: "fog does not cap walk",
			in: func() Input {
				in := calm()
				in.WeatherCode = 45
				return in
			},
			act: Walk, tol: Standard,
			wantScore: 100, wantRate: RatingGreat,
		},
		{
			name: "snow caps at 25",
			in: func() Input {
				in := calm()
				in.WeatherCode = 71
				return in
			},
			act: Walk, tol: Standard,
			wantScore: 25, wantCodes: []string{ReasonSnowOrIce}, wantRate: RatingPoor,
		},
		{
			name: "extreme heat caps at 20",
			in: func() Input {
				in := calm()
				in.ApparentC = 40
				return in
			},
			act: Run, tol: Relaxed,
			wantScore: 20, wantCodes: []string{ReasonExtremeHeat}, wantRate: RatingPoor,
		},
		{
			name: "air quality unavailable marks partial and does not cap",
			in: func() Input {
				in := calm()
				in.AQIEU = nil
				return in
			},
			act: Walk, tol: Standard,
			wantScore: 100, wantCodes: []string{ReasonAirUnavailable}, wantRate: RatingGreat, partial: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := mustScore(t, tc.in(), tc.act, tc.tol)
			if r.Score == nil {
				t.Fatalf("score is nil, want %d", tc.wantScore)
			}
			if *r.Score != tc.wantScore {
				t.Errorf("score = %d, want %d (factors %+v)", *r.Score, tc.wantScore, r.Factors)
			}
			if r.Rating == nil || *r.Rating != tc.wantRate {
				t.Errorf("rating = %v, want %s", r.Rating, tc.wantRate)
			}
			if r.Partial != tc.partial {
				t.Errorf("partial = %v, want %v", r.Partial, tc.partial)
			}
			got := reasonCodes(r)
			want := slices.Clone(tc.wantCodes)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("reasons = %v, want %v", got, want)
			}
		})
	}
}

// TestGoldenV100 pins hand-checked values. If these change, the scoring
// version must change too.
func TestGoldenV100(t *testing.T) {
	// Worked example (SCORING.md §4): run, precip 30%, AQI 35, apparent 12.
	// temp 100, precip 57, wind 100, uv 100, aqi 70, daylight 100
	// (0.25*100 + 0.25*57 + 0.15*100 + 0.05*100 + 0.25*70 + 0.05*100) = 81.75 → 82
	in := calm()
	in.ApparentC = 12
	in.PrecipProbPct = 30
	in.AQIEU = f64(35)
	r := mustScore(t, in, Run, Standard)
	if *r.Score != 82 {
		t.Fatalf("run worked example score = %d, want 82", *r.Score)
	}
	if r.Factors.Precipitation != 57 || *r.Factors.AirQuality != 70 {
		t.Fatalf("factors = %+v, want precip 57 and aqi 70", r.Factors)
	}
}

func TestToleranceScalesWindOnly(t *testing.T) {
	in := calm()
	in.WindKmh = 20
	// Cycle wind curve (0,100),(15,100),(35,0) scaled by 0.8 / 1.0 / 1.25.
	want := map[Tolerance]int{Strict: 50, Standard: 75, Relaxed: 95}
	for tol, w := range want {
		r := mustScore(t, in, Cycle, tol)
		if r.Factors.Wind != w {
			t.Errorf("tolerance %s: wind factor = %d, want %d", tol, r.Factors.Wind, w)
		}
	}
	// Temperature is not tolerance-scaled.
	in2 := calm()
	in2.ApparentC = 30
	a := mustScore(t, in2, Walk, Strict).Factors.Temperature
	b := mustScore(t, in2, Walk, Relaxed).Factors.Temperature
	if a != b {
		t.Errorf("temperature factor changed with tolerance: strict %d, relaxed %d", a, b)
	}
}

func TestToleranceDoesNotRelaxCaps(t *testing.T) {
	in := calm()
	in.AQIEU = f64(85)
	r := mustScore(t, in, Run, Relaxed)
	if *r.Score > 30 {
		t.Fatalf("relaxed tolerance lifted the poor-air cap: score %d", *r.Score)
	}
	if !slices.Contains(reasonCodes(r), ReasonPoorAir) {
		t.Fatalf("missing %s reason: %v", ReasonPoorAir, reasonCodes(r))
	}
}

func TestMissingRequiredInputIsDataMissing(t *testing.T) {
	in := calm()
	in.WindKmh = math.NaN()
	r := mustScore(t, in, Walk, Standard)
	if r.Score != nil || r.Rating != nil {
		t.Fatalf("score/rating should be nil, got %v / %v", r.Score, r.Rating)
	}
	if !slices.Contains(reasonCodes(r), ReasonDataMissing) {
		t.Fatalf("missing %s reason: %v", ReasonDataMissing, reasonCodes(r))
	}
}

func TestInvalidEnumsReturnErrors(t *testing.T) {
	if _, err := Score(calm(), Activity("swim"), Standard); !errors.Is(err, ErrUnknownActivity) {
		t.Fatalf("unknown activity: err = %v", err)
	}
	if _, err := Score(calm(), Walk, Tolerance("loose")); !errors.Is(err, ErrUnknownTolerance) {
		t.Fatalf("unknown tolerance: err = %v", err)
	}
}

func TestRatingBands(t *testing.T) {
	cases := map[int]Rating{
		0: RatingAvoid, 19: RatingAvoid,
		20: RatingPoor, 39: RatingPoor,
		40: RatingFair, 59: RatingFair,
		60: RatingGood, 79: RatingGood,
		80: RatingGreat, 100: RatingGreat,
	}
	for score, want := range cases {
		if got := RatingFor(score); got != want {
			t.Errorf("RatingFor(%d) = %s, want %s", score, got, want)
		}
	}
}

func TestScoreIsDeterministic(t *testing.T) {
	in := calm()
	in.PrecipProbPct = 33
	in.WindKmh = 17
	a := mustScore(t, in, Cycle, Relaxed)
	for i := 0; i < 100; i++ {
		b := mustScore(t, in, Cycle, Relaxed)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("non-deterministic result on iteration %d", i)
		}
	}
}

func TestVersionIsSet(t *testing.T) {
	if Version != "1.0.0" {
		t.Fatalf("Version = %q; bump deliberately with docs/SCORING.md", Version)
	}
}
