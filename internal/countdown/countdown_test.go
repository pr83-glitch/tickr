package countdown

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 11, 12, 0, 0, 0, time.Local)

func TestStartPauseResume(t *testing.T) {
	c := New(10 * time.Minute)
	c.Start(t0)
	if got := c.Remaining(t0.Add(time.Minute)); got != 9*time.Minute {
		t.Fatalf("remaining = %v", got)
	}
	c.Pause(t0.Add(time.Minute))
	// time passes while paused
	if got := c.Remaining(t0.Add(time.Hour)); got != 9*time.Minute {
		t.Fatalf("paused remaining = %v", got)
	}
	c.Resume(t0.Add(time.Hour))
	if got := c.Remaining(t0.Add(time.Hour + time.Minute)); got != 8*time.Minute {
		t.Fatalf("resumed remaining = %v", got)
	}
}

func TestAddAndReset(t *testing.T) {
	c := New(5 * time.Minute)
	c.Add(time.Minute, t0)
	if c.Total != 6*time.Minute || c.Remaining(t0) != 6*time.Minute {
		t.Fatalf("idle add: %v %v", c.Total, c.Remaining(t0))
	}
	c.Add(-10*time.Minute, t0)
	if c.Total != 0 {
		t.Fatalf("idle add below zero: %v", c.Total)
	}
	c.Set(2 * time.Minute)
	c.Start(t0)
	c.Add(time.Minute, t0)
	if got := c.Remaining(t0); got != 3*time.Minute {
		t.Fatalf("running add: %v", got)
	}
	c.Add(-time.Hour, t0)
	if got := c.Remaining(t0); got != time.Second {
		t.Fatalf("running subtract floor: %v", got)
	}
	c.Reset()
	if c.State != Idle || c.Remaining(t0) != c.Total {
		t.Fatalf("reset: %v %v", c.State, c.Remaining(t0))
	}
}

func TestFiresOnceAfterSuspend(t *testing.T) {
	c := New(time.Minute)
	c.Start(t0)
	if c.Check(t0.Add(30 * time.Second)) {
		t.Fatal("fired early")
	}
	// laptop slept for an hour
	late := t0.Add(time.Hour)
	if !c.Check(late) {
		t.Fatal("did not fire after suspend")
	}
	for i := 0; i < 5; i++ {
		if c.Check(late.Add(time.Duration(i) * time.Second)) {
			t.Fatal("fired twice")
		}
	}
	if c.State != Done || c.Remaining(late) != 0 {
		t.Fatalf("state %v", c.State)
	}
	// restart after done uses the full total again
	c.Start(late)
	if c.Remaining(late) != time.Minute {
		t.Fatalf("restart remaining %v", c.Remaining(late))
	}
}

func TestFormat(t *testing.T) {
	cases := map[time.Duration]string{
		10 * time.Minute:                  "10:00",
		10*time.Minute - time.Millisecond: "10:00",
		59 * time.Second:                  "00:59",
		0:                                 "00:00",
		time.Hour + 2*time.Minute + 3*time.Second: "1:02:03",
	}
	for d, want := range cases {
		if got := Format(d); got != want {
			t.Errorf("Format(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestParseDuration(t *testing.T) {
	ok := map[string]time.Duration{
		"90":      90 * time.Minute,
		"1:30":    90 * time.Second,
		"1:20:00": 80 * time.Minute,
		"1h20m":   80 * time.Minute,
		" 45s ":   45 * time.Second,
	}
	for in, want := range ok {
		got, err := ParseDuration(in)
		if err != nil || got != want {
			t.Errorf("ParseDuration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "0", "abc", "-5", "1:x", "1:2:3:4"} {
		if _, err := ParseDuration(bad); err == nil {
			t.Errorf("ParseDuration(%q) should fail", bad)
		}
	}
}

func TestParseRejectsHugeNumbers(t *testing.T) {
	for _, s := range []string{"307445735", "99999999999:00", "1:99999999999", "5000000:00:00"} {
		if d, err := ParseDuration(s); err == nil {
			t.Errorf("%q accepted as %v", s, d)
		}
	}
	if d, err := ParseDuration("600"); err != nil || d != 10*time.Hour {
		t.Errorf("600 → %v %v", d, err)
	}
}
