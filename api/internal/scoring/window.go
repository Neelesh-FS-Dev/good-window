package scoring

import (
	"fmt"
	"math"
	"time"
)

// GoodThreshold is the default score that marks an hour as good (SCORING.md §9).
const GoodThreshold = 60

// Hour is one scored hour on the timeline. Score is nil when the hour could not be scored.
type Hour struct {
	Start time.Time
	Score *int
}

// Window is a maximal run of consecutive hours that meet a threshold.
type Window struct {
	Start     time.Time
	End       time.Time // exclusive
	Hours     int
	MeanScore float64
	Rating    Rating
}

// Windows returns maximal runs of consecutive hours with score >= threshold
// and length >= minHours. Hours must be in chronological order, one per hour.
// An unscored hour breaks a run.
func Windows(hours []Hour, threshold, minHours int) []Window {
	var out []Window
	var run []Hour
	flush := func() {
		if len(run) >= minHours && len(run) > 0 {
			out = append(out, makeWindow(run))
		}
		run = run[:0]
	}
	for i, h := range hours {
		contiguous := i > 0 && h.Start.Equal(hours[i-1].Start.Add(time.Hour))
		if !contiguous && len(run) > 0 {
			flush()
		}
		if h.Score != nil && *h.Score >= threshold {
			run = append(run, h)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func makeWindow(run []Hour) Window {
	sum := 0
	for _, h := range run {
		sum += *h.Score
	}
	mean := float64(sum) / float64(len(run))
	return Window{
		Start:     run[0].Start,
		End:       run[len(run)-1].Start.Add(time.Hour),
		Hours:     len(run),
		MeanScore: math.Round(mean*10) / 10,
		Rating:    RatingFor(int(math.Round(mean))),
	}
}

// Best picks the window with the highest mean score. Ties go to the longer
// window, then the earlier one. ok is false when there are no windows.
func Best(ws []Window) (best Window, ok bool) {
	for i, w := range ws {
		if i == 0 || w.MeanScore > best.MeanScore ||
			(w.MeanScore == best.MeanScore && w.Hours > best.Hours) ||
			(w.MeanScore == best.MeanScore && w.Hours == best.Hours && w.Start.Before(best.Start)) {
			best = w
		}
	}
	return best, len(ws) > 0
}

// activityVerb is the phrase used in the summary line.
var activityVerb = map[Activity]string{
	Walk:   "walk",
	Run:    "run",
	Cycle:  "cycle",
	Dining: "dine outside",
}

// ActivityVerb is the phrase used in summaries and push text, for example "walk".
func ActivityVerb(act Activity) string { return activityVerb[act] }

// Summary is the one-line answer shown on Home. The time zone comes from the
// window's own times, which are already in the location's zone.
func Summary(act Activity, best Window, ok bool) string {
	if !ok {
		return "No good window in the next 48 hours"
	}
	return fmt.Sprintf("Best time to %s: %s", ActivityVerb(act), FormatRange(best.Start, best.End))
}

// FormatRange renders "6–9 PM", "11 AM–1 PM", or "6:30–9 PM".
func FormatRange(start, end time.Time) string {
	sh := hourPart(start)
	eh := hourPart(end) + " " + end.Format("PM")
	if start.Format("PM") != end.Format("PM") {
		sh += " " + start.Format("PM")
	}
	return sh + "–" + eh
}

func hourPart(t time.Time) string {
	if t.Minute() == 0 {
		return t.Format("3")
	}
	return t.Format("3:04")
}
