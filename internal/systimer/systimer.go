// Package systimer is the System tab: run shutdown, reboot, suspend, ... after
// a delay or at a time. The timer lives inside the app; quitting cancels it.
package systimer

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tickr/internal/bigtext"
	"tickr/internal/countdown"
	"tickr/internal/power"
	"tickr/internal/ui"
)

// Mode: in N minutes or at a clock time.
type Mode int

const (
	In Mode = iota
	At
)

// Step is how many minutes + and - (and the wheel) change the time by.
const Step = 5

// WarnBefore is when the full-screen warning appears.
const WarnBefore = 60 * time.Second

// Model is the system tab.
type Model struct {
	env     *ui.Env
	Runner  *power.Runner
	Actions []power.Action
	Action  power.Action
	Mode    Mode
	Minutes int
	AtHour  int
	AtMin   int

	Armed     bool
	Deadline  time.Time
	warnStart time.Time
	lastWall  time.Time // wall-clock time of the last tick, to spot a resume
}

// New makes the tab with the actions this system supports.
func New(env *ui.Env, runner *power.Runner, actions []power.Action) *Model {
	now := env.Now()
	at := now.Add(time.Hour)
	return &Model{env: env, Runner: runner, Actions: actions, Action: power.Shutdown,
		Minutes: 30, AtHour: at.Hour(), AtMin: at.Minute() / 5 * 5}
}

// NextAt returns the next time HH:MM happens (today, or tomorrow if it has
// passed) and whether that is tomorrow.
func NextAt(now time.Time, hour, minute int) (time.Time, bool) {
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if !t.After(now) {
		return t.AddDate(0, 0, 1), true
	}
	return t, false
}

// ParseClock reads "23:30", "2330", "11:30 pm", "11:30pm" or "11pm".
func ParseClock(s string) (int, int, error) {
	bad := fmt.Errorf("use a time like 23:30 or 11:30 pm")
	s = strings.ToLower(strings.TrimSpace(s))
	ampm := ""
	for _, suf := range []string{"am", "pm", "a", "p"} {
		if rest, ok := strings.CutSuffix(s, suf); ok {
			ampm, s = suf[:1], strings.TrimSpace(rest)
			break
		}
	}
	var hs, ms string
	if i := strings.IndexAny(s, ":."); i >= 0 {
		hs, ms = s[:i], s[i+1:]
	} else if len(s) == 4 {
		hs, ms = s[:2], s[2:]
	} else if ampm != "" && len(s) >= 1 && len(s) <= 2 {
		hs, ms = s, "0"
	} else {
		return 0, 0, bad
	}
	h, err1 := strconv.Atoi(hs)
	m, err2 := strconv.Atoi(ms)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, bad
	}
	if ampm != "" {
		if h < 1 || h > 12 {
			return 0, 0, bad
		}
		h %= 12
		if ampm == "p" {
			h += 12
		}
	}
	return h, m, nil
}

// Target is when the action would happen if armed now.
func (m *Model) Target(now time.Time) (time.Time, bool) {
	if m.Mode == At {
		return NextAt(now, m.AtHour, m.AtMin)
	}
	return now.Add(time.Duration(m.Minutes) * time.Minute), false
}

// Remaining time until the action (armed) or the preview (not armed).
func (m *Model) Remaining(now time.Time) time.Duration {
	if m.Armed {
		return max(0, m.Deadline.Sub(now))
	}
	t, _ := m.Target(now)
	return t.Sub(now)
}

// EndTime is when the action will happen, as a wall-clock time. It is now +
// remaining, not the stored deadline: a countdown pauses while the computer
// is suspended, so the end time moves on after a resume.
func (m *Model) EndTime(now time.Time) time.Time {
	return now.Round(0).Add(m.Remaining(now))
}

// whenText is "at 23:30" or "tomorrow 6:00 AM", in the clock's own format
// (12/24 hours).
func (m *Model) whenText(now, t time.Time) string {
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return "at " + m.env.ClockTime(t, false)
	}
	return "tomorrow " + m.env.ClockTime(t, false)
}

// atTime is the "At" setting as a time today.
func (m *Model) atTime(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), m.AtHour, m.AtMin, 0, 0, now.Location())
}

// Warning reports whether the last-60-seconds overlay should show.
func (m *Model) Warning(now time.Time) bool {
	return m.Armed && m.Deadline.Sub(now) <= WarnBefore
}

func (m *Model) busy() bool {
	if m.Armed {
		m.env.Toast("Cancel the scheduled " + strings.ToLower(m.Action.String()) + " first")
		return true
	}
	return false
}

// SetAction picks the action.
func (m *Model) SetAction(a power.Action) tea.Cmd {
	if !m.busy() {
		m.Action = a
	}
	return nil
}

// SelectNumber picks the action with key n (see power.Action.Number).
func (m *Model) SelectNumber(n int) tea.Cmd {
	for _, a := range m.Actions {
		if a.Number() == n {
			return m.SetAction(a)
		}
	}
	for _, a := range power.All {
		if a.Number() == n {
			m.env.Toast(a.String() + " is not available on this system")
		}
	}
	return nil
}

// SetMode picks In or At; picking the active mode again opens the editor.
func (m *Model) SetMode(md Mode) tea.Cmd {
	if m.busy() {
		return nil
	}
	if m.Mode == md {
		return m.Edit()
	}
	m.Mode = md
	return nil
}

// Add changes minutes (In) or the time (At) by n minutes.
func (m *Model) Add(n int) tea.Cmd {
	if m.busy() {
		return nil
	}
	if m.Mode == In {
		if m.Minutes == 1 && n > 1 {
			m.Minutes = 0 // 1 is the lower limit: go 1 → 5, not 1 → 6
		}
		m.Minutes = max(1, min(24*60, m.Minutes+n))
		return nil
	}
	t := (m.AtHour*60 + m.AtMin + n) % (24 * 60)
	if t < 0 {
		t += 24 * 60
	}
	m.AtHour, m.AtMin = t/60, t%60
	return nil
}

// Edit asks for minutes or a time.
func (m *Model) Edit() tea.Cmd {
	if m.busy() {
		return nil
	}
	if m.Mode == In {
		m.env.OpenInput("Run in how many minutes?", "Minutes, e.g. 30 (or 1h30m)", strconv.Itoa(m.Minutes), func(s string) (string, tea.Cmd) {
			d, err := countdown.ParseDuration(s)
			if err != nil {
				return err.Error(), nil
			}
			mins := int((d + time.Minute - 1) / time.Minute)
			if mins > 24*60 {
				return "Use 24 hours or less", nil
			}
			m.Minutes = max(1, mins)
			return "", nil
		})
		return nil
	}
	m.env.OpenInput("Run at what time?", "e.g. 23:30 or 11:30 pm (a time that has passed means tomorrow)",
		m.env.ClockTime(m.atTime(m.env.Now()), false), func(s string) (string, tea.Cmd) {
			h, mi, err := ParseClock(s)
			if err != nil {
				return err.Error(), nil
			}
			m.AtHour, m.AtMin = h, mi
			return "", nil
		})
	return nil
}

// Arm asks for confirmation (default No) and then arms.
func (m *Model) Arm() tea.Cmd {
	if m.Armed {
		m.env.Toast("Already started · r cancels")
		return nil
	}
	now := m.env.Now()
	t, _ := m.Target(now)
	q := fmt.Sprintf("%s %s?", m.Action.Verb(), m.whenText(now, t))
	body := "Tickr must stay open; quitting cancels it.\nYou get a 60-second warning with a Cancel button."
	if m.Runner.Fake {
		body += "\n\nFAKE MODE: nothing will really happen."
	}
	m.env.OpenConfirm(q, body, "Start", func() tea.Cmd {
		m.ArmNow(m.env.Now())
		return nil
	})
	return nil
}

// ArmNow arms without asking.
func (m *Model) ArmNow(now time.Time) {
	m.Deadline, _ = m.Target(now)
	m.Armed = true
	m.warnStart = time.Time{}
	m.lastWall = time.Time{}
	m.env.Toast(fmt.Sprintf("%s %s", m.Action, m.whenText(now, m.Deadline)))
}

// Cancel disarms.
func (m *Model) Cancel() tea.Cmd {
	if !m.Armed {
		return nil
	}
	m.Armed = false
	m.warnStart = time.Time{}
	m.env.Toast(m.Action.String() + " cancelled")
	return nil
}

// ActionDoneMsg reports the result of an asynchronous power action.
type ActionDoneMsg struct {
	Action power.Action
	Err    error
}

// Tick drives the warning and runs the action once at zero.
// Real power actions are returned as a Bubble Tea command so they never block
// the UI event loop.
func (m *Model) Tick(now time.Time) tea.Cmd {
	if !m.Armed {
		return nil
	}
	wall := now.Round(0) // wall clock: keeps counting while the computer sleeps
	gap := !m.lastWall.IsZero() && wall.Sub(m.lastWall) > 5*time.Second
	m.lastWall = wall
	// Woke up (or the app stalled) inside the warning window: start the full
	// 60-second warning again instead of acting right away.
	if gap && m.Deadline.Sub(now) <= WarnBefore {
		m.warnStart = time.Time{}
		m.Deadline = now.Add(WarnBefore)
	}
	if m.Deadline.Sub(now) <= WarnBefore && m.warnStart.IsZero() {
		m.warnStart = now
		// Always give the full warning, even if the deadline passed while the
		// computer was asleep.
		if m.Deadline.Before(now.Add(WarnBefore)) {
			if m.Deadline.Before(now) || m.Deadline.Sub(now) < WarnBefore-2*time.Second {
				m.Deadline = now.Add(WarnBefore)
			}
		}
		m.env.Notifier.Chime()
		m.env.Notifier.Notify(fmt.Sprintf("%s in 60 s", m.Action.Gerund()), "Open Tickr and press Esc to cancel.", true)
	}
	if !now.Before(m.Deadline) {
		m.Armed = false
		m.warnStart = time.Time{}
		act := m.Action
		if m.Runner.Fake {
			// Fake mode logs through the UI toast callback, so run it on the UI loop.
			m.OnActionDone(ActionDoneMsg{Action: act, Err: m.Runner.Run(act)})
			return nil
		}
		r := m.Runner
		return func() tea.Msg {
			return ActionDoneMsg{Action: act, Err: r.Run(act)}
		}
	}
	return nil
}

// OnActionDone reports a failed power action to the user.
func (m *Model) OnActionDone(msg ActionDoneMsg) {
	if msg.Err != nil {
		m.env.OpenMessage(msg.Action.String()+" failed", msg.Err.Error())
		m.env.Notifier.Notify("Tickr: "+msg.Action.String()+" failed", msg.Err.Error(), true)
	}
}

// View draws the tab with hero countdown first and structured schedule controls
// below for visual consistency across all tabs.
func (m *Model) View(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	rem := m.Remaining(now)
	o := ui.LookOptions(m.env.Cfg.Look)
	if !m.Armed {
		o.Color, o.Gradient, o.Shadow = c.UI.T.Faint, false, false
	}

	line := fmt.Sprintf("%s %s", m.Action, m.whenText(now, m.EndTime(now)))

	var status, button ui.Block
	if m.Armed {
		status = ui.Text(c.Badge("●", "STARTED", c.UI.Warn, true) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Text).Bold(true).Render(line))
		button = c.Button("cancel", "✕ Cancel "+m.Action.String(), ui.Danger, m.Cancel)
	} else {
		status = ui.Text(c.Badge("○", "Not started", c.UI.Dim, false) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Text).Render(line))
		button = c.Button("arm", "▶ Start "+m.Action.String(), ui.Primary, m.Arm)
	}

	if c.Zen {
		gap := 1
		if h < 10 {
			gap = 0
		}
		big := bigtext.Fit(m.env.Countdown(rem), o, w, max(1, h-status.H()-gap))
		if gap > 0 {
			return ui.VJoin(ui.Center, status, ui.Spacer(1), ui.Big(big))
		}
		return ui.VJoin(ui.Center, status, ui.Big(big))
	}

	// Action & schedule form controls.
	const labelW = 7
	formBudget := max(1, w-labelW-2)
	var acts []ui.Block
	for _, a := range m.Actions {
		a := a
		kind := ui.Plain
		if a == m.Action {
			kind = ui.Selected
		}
		acts = append(acts, c.Button("act-"+a.String(), fmt.Sprintf("%d %s", a.Number(), a), kind, func() tea.Cmd { return m.SetAction(a) }))
	}
	actRow := ui.Flow(formBudget, 1, acts...)

	inKind, atKind := ui.Selected, ui.Plain
	if m.Mode == At {
		inKind, atKind = ui.Plain, ui.Selected
	}
	if m.Armed {
		if m.Mode == In {
			atKind = ui.Subtle
		} else {
			inKind = ui.Subtle
		}
	}
	wheel := func(md Mode, n int) func() tea.Cmd {
		return func() tea.Cmd {
			if m.busy() {
				return nil
			}
			m.Mode = md
			return m.Add(n)
		}
	}
	inBtn := c.ButtonW("mode-in", fmt.Sprintf("In %d min", m.Minutes), inKind, func() tea.Cmd { return m.SetMode(In) },
		wheel(In, Step), wheel(In, -Step))
	atBtn := c.ButtonW("mode-at", "At "+m.env.ClockTime(m.atTime(now), false), atKind, func() tea.Cmd { return m.SetMode(At) },
		wheel(At, Step), wheel(At, -Step))
	adjKind := ui.Plain
	if m.Armed {
		adjKind = ui.Subtle
	}
	whenRow := ui.Flow(formBudget, 2, ui.HJoin(1, inBtn, atBtn), ui.HJoin(1,
		c.Button("sys-minus", fmt.Sprintf("−%dm", Step), adjKind, func() tea.Cmd { return m.Add(-Step) }),
		c.Button("sys-plus", fmt.Sprintf("+%dm", Step), adjKind, func() tea.Cmd { return m.Add(Step) }),
		c.Button("sys-edit", "✎ Type", adjKind, m.Edit)))

	label := func(s string) ui.Block { return c.Dim(fmt.Sprintf("%-*s", labelW, s)) }
	tight := h < 20
	// Once started the action is fixed (and named in the status line and the
	// Cancel button), so its row is hidden until the action is cancelled.
	form := ui.HJoin(1, label("When"), whenRow)
	if !m.Armed {
		rows := []ui.Block{ui.HJoin(1, label("Action"), actRow)}
		if !tight {
			rows = append(rows, ui.Spacer(1))
		}
		form = ui.VJoin(ui.Start, append(rows, form)...)
	}

	var tail []ui.Block
	if !tight {
		tail = append(tail, ui.Spacer(1), c.Rule(min(w-4, max(form.W, 36))), ui.Spacer(1))
	} else {
		tail = append(tail, ui.Spacer(1))
	}
	tail = append(tail, form, ui.Spacer(1), button)
	if m.Runner.Fake {
		tail = append(tail, c.Dim("⚠ FAKE MODE · actions are only logged"))
	}

	used := status.H() + 1
	if !tight {
		used++
	}
	for _, b := range tail {
		used += b.H()
	}
	if used >= h {
		// Very short window: no blank lines, and the button above the form, so
		// it is the form that gets cut off and not the button.
		big := bigtext.Fit(m.env.Countdown(rem), o, w, max(1, h-status.H()-button.H()-form.H()))
		return ui.VJoin(ui.Center, status, ui.Big(big), button, form)
	}
	big := bigtext.Fit(m.env.Countdown(rem), o, w, max(1, h-used))
	parts := []ui.Block{status}
	if !tight {
		parts = append(parts, ui.Spacer(1))
	}
	parts = append(parts, ui.Big(big))
	parts = append(parts, tail...)
	return ui.VJoin(ui.Center, parts...)
}

// WarningView is the full-screen last-60-seconds overlay.
func (m *Model) WarningView(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	rem := m.Remaining(now)
	o := ui.LookOptions(m.env.Cfg.Look)
	o.Color, o.GradientColor, o.Gradient = c.UI.T.Warn, c.UI.T.Warn2, c.UI.T.Warn2 != ""
	big := bigtext.Fit(m.env.Countdown(rem), o, max(1, w-4), max(1, h-9))
	secs := countdown.DisplaySeconds(rem)
	title := ui.Text(lipgloss.NewStyle().Foreground(c.UI.Warn).Bold(true).Render(
		fmt.Sprintf("⚠ %s in %d s", m.Action.Gerund(), secs)))
	barW := max(14, min(max(big.W, 28), w-6))
	progress := 1.0 - rem.Seconds()/WarnBefore.Seconds()
	bar := c.ProgressBar(barW, progress, c.UI.Warn)
	cancel := c.Button("warn-cancel", "   ✕  CANCEL   ", ui.Danger, m.Cancel)
	return ui.VJoin(ui.Center, title, ui.Spacer(1), ui.Big(big), ui.Spacer(1), bar, ui.Spacer(1), cancel, ui.Spacer(1),
		c.Dim("Esc · Enter · Space · c · q cancels"))
}

// CompactWarning is a one-line warning for windows too small for the overlay.
func (m *Model) CompactWarning(c *ui.Ctx, now time.Time) ui.Block {
	secs := countdown.DisplaySeconds(m.Remaining(now))
	title := ui.Text(ui.Fg(c.UI.Warn).Bold(true).Render(fmt.Sprintf("⚠ %s in %d s", m.Action.Gerund(), secs)))
	cancel := c.Button("warn-cancel", "✕ CANCEL", ui.Danger, m.Cancel)
	return ui.VJoin(ui.Center, title, cancel, c.Dim("Esc cancels"))
}
