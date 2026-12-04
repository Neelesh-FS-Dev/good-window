package worker

import (
	"testing"
	"time"
)

func TestInQuietHours(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 5, h, m, 0, 0, ist) }
	cases := []struct {
		name       string
		now        time.Time
		start, end string
		want       bool
	}{
		{"before midnight window, inside", at(23, 0), "22:00", "07:00", true},
		{"after midnight window, inside", at(3, 30), "22:00", "07:00", true},
		{"window start is inclusive", at(22, 0), "22:00", "07:00", true},
		{"window end is exclusive", at(7, 0), "22:00", "07:00", false},
		{"daytime, outside", at(12, 0), "22:00", "07:00", false},
		{"same-day window inside", at(13, 15), "13:00", "14:00", true},
		{"same-day window outside", at(14, 0), "13:00", "14:00", false},
		{"equal bounds means no quiet period", at(3, 0), "07:00", "07:00", false},
		{"bad input is not quiet", at(3, 0), "nope", "07:00", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := InQuietHours(tc.now, ist, tc.start, tc.end); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestQuietHoursUsesUserZoneNotUTC(t *testing.T) {
	// 23:30 IST is 18:00 UTC. A 22:00–07:00 quiet window must apply in IST, not UTC.
	ist := time.FixedZone("IST", 5*3600+1800)
	now := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)
	if !InQuietHours(now, ist, "22:00", "07:00") {
		t.Fatal("23:30 IST should be quiet")
	}
	if InQuietHours(now, time.UTC, "22:00", "07:00") {
		t.Fatal("18:00 UTC should not be quiet in UTC")
	}
}
