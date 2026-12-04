package worker

import (
	"strconv"
	"strings"
	"time"
)

// InQuietHours reports whether now falls inside [start, end) in loc. Both bounds are
// "HH:MM". A window that crosses midnight (22:00–07:00) is handled. start == end means no quiet period.
func InQuietHours(now time.Time, loc *time.Location, start, end string) bool {
	s, ok1 := parseHHMM(start)
	e, ok2 := parseHHMM(end)
	if !ok1 || !ok2 || s == e {
		return false
	}
	local := now.In(loc)
	m := local.Hour()*60 + local.Minute()
	if s < e {
		return m >= s && m < e
	}
	return m >= s || m < e
}

func parseHHMM(v string) (int, bool) {
	parts := strings.Split(v, ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
