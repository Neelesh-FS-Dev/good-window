package scoring

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 4, 18, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))

// hours builds a timeline starting at t0. Each score is nil when value < 0.
func hours(values ...int) []Hour {
	out := make([]Hour, len(values))
	for i, v := range values {
		h := Hour{Start: t0.Add(time.Duration(i) * time.Hour)}
		if v >= 0 {
			s := v
			h.Score = &s
		}
		out[i] = h
	}
	return out
}

func TestWindowsFindsRuns(t *testing.T) {
	tests := []struct {
		name      string
		values    []int
		threshold int
		minHours  int
		want      [][2]int // [startIndex, length]
	}{
		{"single run", []int{10, 70, 80, 75, 20}, 60, 1, [][2]int{{1, 3}}},
		{"two runs separated by a dip", []int{70, 70, 40, 70, 70, 70}, 60, 1, [][2]int{{0, 2}, {3, 3}}},
		{"min hours filters short runs", []int{70, 10, 70, 70}, 60, 2, [][2]int{{2, 2}}},
		{"unscored hour breaks a run", []int{70, 70, -1, 70, 70}, 60, 2, [][2]int{{0, 2}, {3, 2}}},
		{"no runs", []int{10, 20, 30}, 60, 1, nil},
		{"empty timeline", nil, 60, 1, nil},
		{"run reaching the end", []int{10, 80, 80}, 60, 2, [][2]int{{1, 2}}},
		{"threshold is inclusive", []int{60, 60, 59}, 60, 2, [][2]int{{0, 2}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Windows(hours(tc.values...), tc.threshold, tc.minHours)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d windows, want %d: %+v", len(got), len(tc.want), got)
			}
			for i, w := range tc.want {
				if !got[i].Start.Equal(t0.Add(time.Duration(w[0])*time.Hour)) || got[i].Hours != w[1] {
					t.Errorf("window %d = start %s hours %d, want index %d length %d",
						i, got[i].Start, got[i].Hours, w[0], w[1])
				}
			}
		})
	}
}

func TestWindowEndIsExclusive(t *testing.T) {
	ws := Windows(hours(70, 80, 90), 60, 1)
	if len(ws) != 1 {
		t.Fatalf("want one window, got %d", len(ws))
	}
	if want := t0.Add(3 * time.Hour); !ws[0].End.Equal(want) {
		t.Errorf("End = %s, want %s", ws[0].End, want)
	}
	if ws[0].MeanScore != 80 || ws[0].Rating != RatingGreat {
		t.Errorf("mean %v rating %s, want 80 great", ws[0].MeanScore, ws[0].Rating)
	}
}

func TestBestPicksHighestMeanThenLongerThenEarlier(t *testing.T) {
	// Highest mean wins over longer length.
	ws := Windows(hours(65, 65, 65, 10, 90, 90), 60, 1)
	best, ok := Best(ws)
	if !ok || best.MeanScore != 90 {
		t.Fatalf("best = %+v ok=%v, want mean 90", best, ok)
	}

	// Equal mean: longer wins.
	ws = Windows(hours(70, 70, 10, 70, 70, 70), 60, 1)
	best, _ = Best(ws)
	if best.Hours != 3 {
		t.Fatalf("equal mean: best hours = %d, want 3", best.Hours)
	}

	// Equal mean and length: earlier wins.
	ws = Windows(hours(70, 70, 10, 70, 70), 60, 1)
	best, _ = Best(ws)
	if !best.Start.Equal(t0) {
		t.Fatalf("equal mean and length: best start = %s, want %s", best.Start, t0)
	}
}

func TestBestEmpty(t *testing.T) {
	if _, ok := Best(nil); ok {
		t.Fatal("Best(nil) reported ok")
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestSummaryFormatting(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	mk := func(sh, sm, eh, em int) Window {
		s := time.Date(2026, 12, 4, sh, sm, 0, 0, ist)
		e := time.Date(2026, 12, 4+boolInt(eh < sh), eh, em, 0, 0, ist)
		return Window{Start: s, End: e, Hours: 1}
	}
	tests := []struct {
		name string
		act  Activity
		w    Window
		ok   bool
		want string
	}{
		{"same meridiem", Walk, mk(18, 0, 21, 0), true, "Best time to walk: 6–9 PM"},
		{"crosses meridiem", Walk, mk(11, 0, 13, 0), true, "Best time to walk: 11 AM–1 PM"},
		{"half hour start", Run, mk(18, 30, 21, 0), true, "Best time to run: 6:30–9 PM"},
		{"midnight end", Cycle, mk(22, 0, 0, 0), true, "Best time to cycle: 10 PM–12 AM"},
		{"dining verb", Dining, mk(19, 0, 21, 0), true, "Best time to dine outside: 7–9 PM"},
		{"no window", Walk, Window{}, false, "No good window in the next 48 hours"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Summary(tc.act, tc.w, tc.ok); got != tc.want {
				t.Errorf("Summary = %q, want %q", got, tc.want)
			}
		})
	}
}
