package service

import (
	"testing"
	"time"

	"goodwind/api/internal/model"
	"goodwind/api/internal/scoring"
)

var ist = time.FixedZone("IST", 5*3600+1800)

// fcFrom builds hours from start, one per hour, calm and daytime.
func fcFrom(start time.Time, n int) model.Forecast {
	fc := model.Forecast{Provider: "test"}
	for i := 0; i < n; i++ {
		fc.Hours = append(fc.Hours, model.HourForecast{
			Time: start.Add(time.Duration(i) * time.Hour), ApparentC: 15, PrecipProbPct: 5,
			WindKmh: 8, GustKmh: 10, UVIndex: 2, WeatherCode: 1, IsDay: true,
		})
	}
	return fc
}

func TestBuildTimelineHorizonStartsAtLocalHour(t *testing.T) {
	// 18:20 IST. The first hour must be 18:00 IST, not 18:00 UTC.
	now := time.Date(2026, 12, 4, 18, 20, 0, 0, ist)
	fc := fcFrom(time.Date(2026, 12, 4, 0, 0, 0, 0, ist), 96)
	tl, err := BuildTimeline(fc, nil, scoring.Walk, scoring.Standard, now, ist)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl) != Horizon {
		t.Fatalf("len = %d, want %d", len(tl), Horizon)
	}
	if tl[0].Time.Format("15:04") != "18:00" || tl[0].Time.Location() != ist {
		t.Fatalf("first hour = %v, want 18:00 IST", tl[0].Time)
	}
	if !tl[len(tl)-1].Time.Equal(time.Date(2026, 12, 6, 17, 0, 0, 0, ist)) {
		t.Fatalf("last hour = %v", tl[len(tl)-1].Time)
	}
}

func TestBuildTimelineMissingHourIsDataMissing(t *testing.T) {
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, ist)
	fc := fcFrom(now, 48)
	fc.Hours[3].Missing = true
	tl, _ := BuildTimeline(fc, nil, scoring.Walk, scoring.Standard, now, ist)
	if tl[3].Score != nil || tl[3].Rating != nil {
		t.Fatalf("missing hour scored: %+v", tl[3])
	}
	if len(tl[3].Reasons) == 0 || tl[3].Reasons[0].Code != scoring.ReasonDataMissing {
		t.Fatalf("missing hour reasons = %+v", tl[3].Reasons)
	}
	if tl[2].Score == nil || tl[4].Score == nil {
		t.Fatal("neighbors of a missing hour should still score")
	}
}

func TestBuildTimelineUsesAirQualityByInstant(t *testing.T) {
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, ist)
	fc := fcFrom(now, 48)
	bad := 120.0
	aq := &model.AirQuality{Provider: "test"}
	// Only the 19:00 hour has AQI, and it is very poor.
	aq.Hours = append(aq.Hours, model.AirQualityHour{Time: now.Add(time.Hour), EAQI: &bad})
	tl, _ := BuildTimeline(fc, aq, scoring.Walk, scoring.Standard, now, ist)
	// Hour 0 has no AQI value of its own, so it is scored without air quality and marked partial.
	if tl[0].AQI != nil || !tl[0].Partial {
		t.Fatalf("hour 0 should be partial with no AQI: %+v", tl[0])
	}
	if tl[1].AQI == nil || *tl[1].Score > 10 {
		t.Fatalf("hour 1 should be capped by very poor air, score=%v", tl[1].Score)
	}
}

func TestBuildTimelineNoAirQualityIsPartial(t *testing.T) {
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, ist)
	fc := fcFrom(now, 48)
	tl, _ := BuildTimeline(fc, nil, scoring.Run, scoring.Standard, now, ist)
	if !tl[0].Partial || tl[0].Factors.AirQuality != nil {
		t.Fatalf("expected partial without air quality: %+v", tl[0])
	}
}
