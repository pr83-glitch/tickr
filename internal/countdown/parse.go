package countdown

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// maxSeconds keeps typed numbers far below the point where they would
// overflow a time.Duration (about 292 years); callers set tighter limits.
const maxSeconds = 1000 * 3600

var errTooLong = errors.New("that is too long")

// ParseDuration reads what a person types for a timer:
//
//	"90"      → 90 minutes
//	"1:30"    → 1 minute 30 seconds (m:ss)
//	"1:20:00" → 1 hour 20 minutes (h:mm:ss)
//	"1h20m", "45s", "2h" → Go-style durations
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, errors.New("empty")
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n <= 0 {
			return 0, errors.New("must be more than zero")
		}
		if n > maxSeconds/60 {
			return 0, errTooLong
		}
		return time.Duration(n) * time.Minute, nil
	}
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) > 3 {
			return 0, errors.New("too many ':'")
		}
		var total int
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil || n < 0 {
				return 0, errors.New("not a number: " + p)
			}
			if n > maxSeconds || total > maxSeconds {
				return 0, errTooLong
			}
			total = total*60 + n
		}
		if total > maxSeconds {
			return 0, errTooLong
		}
		if total <= 0 {
			return 0, errors.New("must be more than zero")
		}
		return time.Duration(total) * time.Second, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, errors.New("use 90, 1:30 or 1h20m")
	}
	if d <= 0 {
		return 0, errors.New("must be more than zero")
	}
	return d, nil
}
