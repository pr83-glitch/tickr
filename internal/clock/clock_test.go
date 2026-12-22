package clock

import (
	"testing"
	"time"
)

func TestTimeText(t *testing.T) {
	at := time.Date(2026, 11, 12, 9, 5, 7, 0, time.UTC)
	pm := time.Date(2026, 11, 12, 21, 5, 7, 0, time.UTC)
	cases := []struct {
		now              time.Time
		h24, secs, lz    bool
		want, wantMarker string
	}{
		{at, false, false, false, "9:05", "AM"},
		{at, false, false, true, "09:05", "AM"},
		{pm, false, true, false, "9:05:07", "PM"},
		{at, true, false, false, "9:05", ""},
		{at, true, false, true, "09:05", ""},
		{pm, true, true, false, "21:05:07", ""},
	}
	for _, c := range cases {
		got, mk := TimeText(c.now, c.h24, c.secs, c.lz)
		if got != c.want || mk != c.wantMarker {
			t.Errorf("TimeText(%v,%v,%v,%v) = %q %q, want %q %q", c.now.Hour(), c.h24, c.secs, c.lz, got, mk, c.want, c.wantMarker)
		}
	}
}
