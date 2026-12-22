// Package countdown is a small, pure countdown engine. It is based on a
// deadline (not on counting ticks), so it stays correct after lag, terminal
// resizes or a laptop suspend. The current time is always passed in, so tests
// can use fake clocks.
package countdown

import "time"

// State of a countdown.
type State int

const (
	Idle State = iota
	Running
	Paused
	Done
)

func (s State) String() string {
	switch s {
	case Running:
		return "running"
	case Paused:
		return "paused"
	case Done:
		return "done"
	}
	return "idle"
}

// Countdown counts down from Total.
type Countdown struct {
	Total     time.Duration
	State     State
	deadline  time.Time     // set while running
	remaining time.Duration // kept while paused or idle
	fired     bool
}

// New returns an idle countdown of d.
func New(d time.Duration) Countdown {
	return Countdown{Total: d, remaining: d}
}

// Set changes the total while idle (or done) and resets the remaining time.
func (c *Countdown) Set(d time.Duration) {
	if d < 0 {
		d = 0
	}
	c.Total = d
	c.remaining = d
	c.State = Idle
	c.fired = false
}

// Start begins counting from Total (or resumes when paused).
func (c *Countdown) Start(now time.Time) {
	switch c.State {
	case Running:
		return
	case Paused:
		c.Resume(now)
		return
	case Done:
		c.remaining = c.Total
	}
	if c.remaining <= 0 {
		c.remaining = c.Total
	}
	if c.remaining <= 0 {
		return
	}
	c.deadline = now.Add(c.remaining)
	c.State = Running
	c.fired = false
}

// Pause keeps the remaining time.
func (c *Countdown) Pause(now time.Time) {
	if c.State != Running {
		return
	}
	c.remaining = c.deadline.Sub(now)
	if c.remaining < 0 {
		c.remaining = 0
	}
	c.State = Paused
}

// Resume continues a paused countdown.
func (c *Countdown) Resume(now time.Time) {
	if c.State != Paused {
		return
	}
	c.deadline = now.Add(c.remaining)
	c.State = Running
}

// Toggle starts, pauses or resumes.
func (c *Countdown) Toggle(now time.Time) {
	switch c.State {
	case Running:
		c.Pause(now)
	case Paused:
		c.Resume(now)
	default:
		c.Start(now)
	}
}

// Reset returns to idle with the full total.
func (c *Countdown) Reset() {
	c.State = Idle
	c.remaining = c.Total
	c.fired = false
}

// Add changes the time by d (negative to subtract). While running it moves the
// deadline; otherwise it changes the total. Never goes below zero (idle) or
// below one second (running).
func (c *Countdown) Add(d time.Duration, now time.Time) {
	switch c.State {
	case Running:
		rem := c.deadline.Sub(now) + d
		if rem < time.Second {
			rem = time.Second
		}
		c.deadline = now.Add(rem)
		c.Total += d
		if c.Total < rem {
			c.Total = rem
		}
	case Paused:
		c.remaining += d
		if c.remaining < time.Second {
			c.remaining = time.Second
		}
		c.Total += d
		if c.Total < c.remaining {
			c.Total = c.remaining
		}
	default:
		t := c.Total + d
		if t < 0 {
			t = 0
		}
		c.Set(t)
	}
}

// Remaining time at now.
func (c *Countdown) Remaining(now time.Time) time.Duration {
	switch c.State {
	case Running:
		r := c.deadline.Sub(now)
		if r < 0 {
			return 0
		}
		return r
	case Done:
		return 0
	}
	return c.remaining
}

// Deadline returns the end time while running.
func (c *Countdown) Deadline() time.Time { return c.deadline }

// Progress returns 0..1 of elapsed time.
func (c *Countdown) Progress(now time.Time) float64 {
	if c.Total <= 0 {
		return 0
	}
	p := 1 - float64(c.Remaining(now))/float64(c.Total)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// Check reports true exactly once, when a running countdown reaches zero.
// If the deadline passed long ago (e.g. during suspend) it still fires once.
func (c *Countdown) Check(now time.Time) bool {
	if c.State != Running || c.fired {
		return false
	}
	if !now.Before(c.deadline) {
		c.State = Done
		c.fired = true
		c.remaining = 0
		return true
	}
	return false
}

// Active reports whether it is running or paused.
func (c *Countdown) Active() bool { return c.State == Running || c.State == Paused }

// DisplaySeconds rounds the remaining time up to whole seconds, so a fresh
// 10:00 shows 10:00 (not 09:59) and the display reaches 0 exactly at the end.
func DisplaySeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int((d + time.Second - 1) / time.Second)
}

// Format shows mm:ss, or h:mm:ss for an hour or more.
func Format(d time.Duration) string { return FormatLZ(d, true) }

// FormatLZ is Format with a choice for the first number: 05:00 (leading
// zero) or 5:00. Hours never get a leading zero.
func FormatLZ(d time.Duration, leadingZero bool) string {
	s := DisplaySeconds(d)
	h, m, sec := s/3600, (s/60)%60, s%60
	if h > 0 {
		return itoa(h) + ":" + pad2(m) + ":" + pad2(sec)
	}
	if !leadingZero {
		return itoa(m) + ":" + pad2(sec)
	}
	return pad2(m) + ":" + pad2(sec)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
