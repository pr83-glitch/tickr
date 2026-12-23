package timer

import (
	"testing"
	"time"

	"tickr/internal/config"
	"tickr/internal/countdown"
	"tickr/internal/notify"
	"tickr/internal/ui"
)

func TestTimerRunsAndFlashes(t *testing.T) {
	now := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)
	cfg := config.Default()
	m := New(&ui.Env{Cfg: &cfg, Notifier: &notify.Notifier{}, Now: func() time.Time { return now }, Toast: func(string) {}})
	m.SetPreset(1)
	m.Toggle()
	now = now.Add(30 * time.Second)
	m.Tick(now)
	m.Toggle() // pause
	now = now.Add(time.Hour)
	if got := m.CD.Remaining(now); got != 30*time.Second {
		t.Fatal("pause lost time:", got)
	}
	m.Toggle()
	now = now.Add(30 * time.Second)
	m.Tick(now)
	if m.CD.State != countdown.Done || !m.Flashing(now) {
		t.Fatal("did not finish")
	}
	m.Reset()
	if m.Flashing(now) || m.CD.Remaining(now) != time.Minute {
		t.Fatal("reset")
	}
}
