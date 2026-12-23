package systimer

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/config"
	"tickr/internal/notify"
	"tickr/internal/power"
	"tickr/internal/theme"
	"tickr/internal/ui"
)

func setup(now *time.Time) (*Model, *[]string, *func() tea.Cmd) {
	cfg := config.Default()
	st := config.State{}
	var confirm func() tea.Cmd
	e := &ui.Env{Cfg: &cfg, State: &st, Notifier: &notify.Notifier{},
		Now: func() time.Time { return *now }, Toast: func(string) {}, SaveState: func() {},
		OpenConfirm: func(_, _, _ string, yes func() tea.Cmd) { confirm = yes },
		OpenMessage: func(string, string) {},
	}
	var ran []string
	r := &power.Runner{Fake: true, Log: func(s string) { ran = append(ran, s) },
		Exec: func(string, ...string) error { panic("real power action in test") }}
	return New(e, r, power.All), &ran, &confirm
}

func TestNextAt(t *testing.T) {
	now := time.Date(2026, 11, 11, 23, 31, 0, 0, time.Local)
	at, tomorrow := NextAt(now, 23, 30)
	if !tomorrow || at.Day() != 12 || at.Hour() != 23 {
		t.Fatal(at, tomorrow)
	}
	at, tomorrow = NextAt(now, 23, 45)
	if tomorrow || at.Day() != 11 {
		t.Fatal(at, tomorrow)
	}
	m, _, _ := setup(&now)
	if got := m.whenText(now, at); got != "at 11:45 PM" {
		t.Fatal(got)
	}
	m.env.Cfg.Clock.Hour24, m.env.Cfg.Clock.LeadingZero = true, true
	at, _ = NextAt(now, 6, 0)
	if got := m.whenText(now, at); got != "tomorrow 06:00" {
		t.Fatal(got)
	}
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string][2]int{"23:30": {23, 30}, "0730": {7, 30}, "7.05": {7, 5},
		"11:30 pm": {23, 30}, "11:30PM": {23, 30}, "12am": {0, 0}, "12:15 pm": {12, 15}, "7a": {7, 0}} {
		h, m, err := ParseClock(in)
		if err != nil || h != want[0] || m != want[1] {
			t.Errorf("%q: %d %d %v", in, h, m, err)
		}
	}
	for _, bad := range []string{"24:00", "12:60", "abc", "123", "13pm", "0am", "pm"} {
		if _, _, err := ParseClock(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

// step ticks once a second for d, like the app does while armed.
func step(m *Model, now *time.Time, d time.Duration) {
	for end := now.Add(d); now.Before(end); {
		*now = now.Add(time.Second)
		m.Tick(*now)
	}
}

func TestArmWarnRunOnce(t *testing.T) {
	now := time.Date(2026, 11, 11, 22, 0, 0, 0, time.Local)
	m, ran, confirm := setup(&now)
	m.Minutes = 2
	m.Arm()
	if m.Armed || *confirm == nil {
		t.Fatal("must ask before arming")
	}
	(*confirm)()
	if !m.Armed {
		t.Fatal("not armed")
	}
	step(m, &now, 30*time.Second)
	if m.Warning(now) {
		t.Fatal("warning too early")
	}
	step(m, &now, 31*time.Second) // 59 s left
	if !m.Warning(now) {
		t.Fatal("no warning in last minute")
	}
	step(m, &now, 61*time.Second)
	if len(*ran) != 1 || (*ran)[0] != "FAKE: would run systemctl --no-block --no-ask-password poweroff" {
		t.Fatalf("ran %v", *ran)
	}
	if m.Armed {
		t.Fatal("still armed after running")
	}
}

func TestCancel(t *testing.T) {
	now := time.Date(2026, 11, 11, 22, 0, 0, 0, time.Local)
	m, ran, _ := setup(&now)
	m.Minutes = 1
	m.ArmNow(now)
	m.Tick(now.Add(10 * time.Second))
	m.Cancel()
	m.Tick(now.Add(2 * time.Minute))
	if len(*ran) != 0 || m.Armed {
		t.Fatal("ran after cancel")
	}
}

func TestSuspendPastDeadlineStillWarns(t *testing.T) {
	now := time.Date(2026, 11, 11, 22, 0, 0, 0, time.Local)
	m, ran, _ := setup(&now)
	m.Minutes = 5
	m.ArmNow(now)
	now = now.Add(3 * time.Hour) // slept through it
	m.Tick(now)
	if len(*ran) != 0 || !m.Warning(now) {
		t.Fatal("should warn first, not act at once")
	}
	step(m, &now, 61*time.Second)
	if len(*ran) != 1 {
		t.Fatal("did not run after the warning")
	}
}

func TestSuspendDuringWarningRestartsIt(t *testing.T) {
	now := time.Date(2026, 11, 11, 22, 0, 0, 0, time.Local)
	m, ran, _ := setup(&now)
	m.Minutes = 2
	m.ArmNow(now)
	step(m, &now, 90*time.Second) // warning shows, 30 s left
	if !m.Warning(now) {
		t.Fatal("no warning")
	}
	now = now.Add(time.Hour) // lid closed during the warning
	m.Tick(now)
	if len(*ran) != 0 {
		t.Fatal("acted right after waking")
	}
	if left := m.Remaining(now); left < 59*time.Second {
		t.Fatalf("warning not restarted, %v left", left)
	}
	step(m, &now, 61*time.Second)
	if len(*ran) != 1 {
		t.Fatal("did not run after the new warning")
	}
}

func TestWheelDoesNotChangeModeWhileArmed(t *testing.T) {
	now := time.Date(2026, 11, 11, 22, 0, 0, 0, time.Local)
	m, _, _ := setup(&now)
	m.ArmNow(now)
	c := &ui.Ctx{UI: theme.NewUI("system", "")}
	b := m.View(c, 100, 30, now)
	for _, z := range b.Zones {
		if z.ID == "mode-at" && z.Inc != nil {
			z.Inc()
		}
	}
	if m.Mode != In {
		t.Fatal("mode changed while armed")
	}
}

func TestRealActionRunsAsync(t *testing.T) {
	now := time.Date(2026, 11, 11, 22, 0, 0, 0, time.Local)
	cfg := config.Default()
	st := config.State{}
	var errTitle, errBody string
	e := &ui.Env{Cfg: &cfg, State: &st, Notifier: &notify.Notifier{},
		Now: func() time.Time { return now }, Toast: func(string) {}, SaveState: func() {},
		OpenMessage: func(title, body string) { errTitle, errBody = title, body },
	}
	var calls int
	r := &power.Runner{
		Exec: func(name string, args ...string) error {
			calls++
			return errors.New("boom")
		},
	}
	m := New(e, r, power.All)
	m.Action = power.Suspend
	m.Minutes = 1
	m.ArmNow(now)

	var cmd tea.Cmd
	for end := now.Add(61 * time.Second); now.Before(end); {
		now = now.Add(time.Second)
		if c := m.Tick(now); c != nil {
			cmd = c
		}
	}
	if calls != 0 {
		t.Fatalf("power action ran synchronously inside Tick (%d calls)", calls)
	}
	if cmd == nil {
		t.Fatal("expected async command for real power action")
	}
	if m.Armed {
		t.Fatal("still armed after deadline")
	}
	msg := cmd()
	done, ok := msg.(ActionDoneMsg)
	if !ok {
		t.Fatalf("unexpected msg %T", msg)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call, got %d", calls)
	}
	m.OnActionDone(done)
	if errTitle != "Suspend failed" || errBody != "boom" {
		t.Fatalf("got error dialog %q: %q", errTitle, errBody)
	}
}
