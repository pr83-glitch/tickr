package pomodoro

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/config"
	"tickr/internal/countdown"
	"tickr/internal/notify"
	"tickr/internal/ui"
)

func env(now *time.Time) *ui.Env {
	cfg := config.Default()
	st := config.State{}
	return &ui.Env{
		Cfg: &cfg, State: &st, Notifier: &notify.Notifier{},
		Now: func() time.Time { return *now }, Toast: func(string) {}, SaveState: func() {}, SaveConfig: func() {},
		OpenInput: func(string, string, string, func(string) (string, tea.Cmd)) {},
	}
}

func finish(m *Model, now *time.Time) {
	*now = now.Add(m.CD.Remaining(*now) + time.Second)
	m.Tick(*now)
}

func TestFullCycle(t *testing.T) {
	now := time.Date(2026, 11, 11, 9, 0, 0, 0, time.Local)
	e := env(&now)
	m := New(e)
	m.Toggle()
	for round := 1; round <= 4; round++ {
		if m.Phase != Focus || m.Round() != round {
			t.Fatalf("round %d: phase %v round %d", round, m.Phase, m.Round())
		}
		finish(m, &now) // focus done → break auto-starts
		want := ShortBreak
		if round == 4 {
			want = LongBreak
		}
		if m.Phase != want || m.CD.State != countdown.Running {
			t.Fatalf("after focus %d: %v %v", round, m.Phase, m.CD.State)
		}
		finish(m, &now) // break done → focus does NOT auto-start
		if m.Phase != Focus || m.CD.State != countdown.Idle {
			t.Fatalf("after break %d: %v %v", round, m.Phase, m.CD.State)
		}
		m.Toggle()
	}
	if e.State.PomodoroToday != 4 || m.Round() != 1 {
		t.Fatalf("done today %d round %d", e.State.PomodoroToday, m.Round())
	}
}

func TestSkipNotCounted(t *testing.T) {
	now := time.Date(2026, 11, 11, 9, 0, 0, 0, time.Local)
	e := env(&now)
	m := New(e)
	m.Skip()
	if m.Phase != ShortBreak || e.State.PomodoroToday != 0 || m.CD.State != countdown.Idle {
		t.Fatalf("%v %d %v", m.Phase, e.State.PomodoroToday, m.CD.State)
	}
	m.Skip()
	if m.Phase != Focus || m.Round() != 2 {
		t.Fatalf("%v round %d", m.Phase, m.Round())
	}
}

func TestAutoStartOptions(t *testing.T) {
	now := time.Date(2026, 11, 11, 9, 0, 0, 0, time.Local)
	e := env(&now)
	e.Cfg.Pomodoro.AutoStartBreaks = false
	e.Cfg.Pomodoro.AutoStartFocus = true
	m := New(e)
	m.Toggle()
	finish(m, &now)
	if m.Phase != ShortBreak || m.CD.State != countdown.Idle {
		t.Fatal("break should wait")
	}
	m.Toggle()
	finish(m, &now)
	if m.Phase != Focus || m.CD.State != countdown.Running {
		t.Fatal("focus should auto-start")
	}
}

func TestMidnightReset(t *testing.T) {
	now := time.Date(2026, 11, 11, 23, 50, 0, 0, time.Local)
	e := env(&now)
	m := New(e)
	m.Toggle()
	finish(m, &now) // 00:15 next day? 23:50+25m = 00:15
	if e.State.PomodoroToday != 1 {
		t.Fatalf("count %d", e.State.PomodoroToday)
	}
	now = time.Date(2026, 11, 13, 8, 0, 0, 0, time.Local)
	if m.DoneToday(now) != 0 {
		t.Fatal("count not reset at midnight")
	}
}

func TestSettingsChangeWhileIdle(t *testing.T) {
	now := time.Date(2026, 11, 11, 9, 0, 0, 0, time.Local)
	e := env(&now)
	m := New(e)
	e.Cfg.Pomodoro.Focus = 50
	m.Sync()
	if m.CD.Total != 50*time.Minute {
		t.Fatal(m.CD.Total)
	}
}

func TestPlusMinusStayWhileIdle(t *testing.T) {
	now := time.Date(2026, 11, 11, 9, 0, 0, 0, time.Local)
	e := env(&now)
	m := New(e)
	m.Add(time.Minute)
	m.Sync() // View does this every frame
	if m.CD.Total != 26*time.Minute {
		t.Fatalf("+1 min undone: %v", m.CD.Total)
	}
	e.Cfg.Pomodoro.Focus = 30 // a changed setting still applies
	m.Sync()
	if m.CD.Total != 30*time.Minute {
		t.Fatalf("setting not applied: %v", m.CD.Total)
	}
	for range 40 {
		m.Add(-time.Minute)
	}
	if m.CD.Total != time.Minute {
		t.Fatalf("went below one minute: %v", m.CD.Total)
	}
}
