// Package pomodoro is the Pomodoro tab: focus and break phases.
package pomodoro

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/bigtext"
	"tickr/internal/countdown"
	"tickr/internal/ui"
)

// Phase of the cycle.
type Phase int

const (
	Focus Phase = iota
	ShortBreak
	LongBreak
)

func (p Phase) String() string {
	return [...]string{"Focus", "Short break", "Long break"}[p]
}

// Model is the pomodoro tab.
type Model struct {
	env   *ui.Env
	Phase Phase
	CD    countdown.Countdown
	// Completed focus rounds in the current cycle (reset after a long break).
	Completed int
	// synced is the phase length last taken from the settings. Sync only
	// resets an idle phase when the setting changes, so +/- adjustments stay.
	synced time.Duration
}

// New starts at Focus, round 1.
func New(env *ui.Env) *Model {
	m := &Model{env: env}
	m.newPhase()
	return m
}

// newPhase sets an idle countdown of the current phase's configured length.
func (m *Model) newPhase() {
	m.synced = m.phaseLen(m.Phase)
	m.CD = countdown.New(m.synced)
}

func (m *Model) phaseLen(p Phase) time.Duration {
	c := m.env.Cfg.Pomodoro
	switch p {
	case ShortBreak:
		return time.Duration(c.ShortBreak) * time.Minute
	case LongBreak:
		return time.Duration(c.LongBreak) * time.Minute
	}
	return time.Duration(c.Focus) * time.Minute
}

// Running reports a running or paused phase.
func (m *Model) Running() bool { return m.CD.Active() }

// Sync updates an idle phase to changed settings.
func (m *Model) Sync() {
	if l := m.phaseLen(m.Phase); m.CD.State == countdown.Idle && l != m.synced {
		m.synced = l
		m.CD.Set(l)
	}
}

// Toggle starts, pauses or resumes.
func (m *Model) Toggle() tea.Cmd {
	m.Sync()
	m.CD.Toggle(m.env.Now())
	return nil
}

// Reset goes back to Focus, round 1, stopped.
func (m *Model) Reset() tea.Cmd {
	m.Phase = Focus
	m.Completed = 0
	m.newPhase()
	return nil
}

// Skip jumps to the next phase. A skipped focus round is not counted as done.
func (m *Model) Skip() tea.Cmd {
	m.advance(m.env.Now(), false)
	return nil
}

// Add changes the current phase by d.
func (m *Model) Add(d time.Duration) tea.Cmd {
	if m.CD.State == countdown.Idle && m.CD.Total+d < time.Minute {
		return nil // keep at least one minute
	}
	m.CD.Add(d, m.env.Now())
	return nil
}

// Round is the focus round number shown (1-based).
func (m *Model) Round() int {
	r := m.env.Cfg.Pomodoro.Rounds
	if m.Phase == Focus {
		return m.Completed%r + 1
	}
	if m.Completed == 0 {
		return r
	}
	return (m.Completed-1)%r + 1
}

// DoneToday returns today's finished focus rounds, resetting at midnight.
func (m *Model) DoneToday(now time.Time) int {
	st := m.env.State
	today := now.Format("2006-01-02")
	if st.PomodoroDate != today {
		st.PomodoroDate = today
		st.PomodoroToday = 0
		m.env.SaveState()
	}
	return st.PomodoroToday
}

func (m *Model) advance(now time.Time, finished bool) {
	cfg := m.env.Cfg.Pomodoro
	var autoStart bool
	switch m.Phase {
	case Focus:
		if finished {
			m.DoneToday(now)
			m.env.State.PomodoroToday++
			m.env.SaveState()
		}
		m.Completed++
		if m.Completed%cfg.Rounds == 0 {
			m.Phase = LongBreak
		} else {
			m.Phase = ShortBreak
		}
		autoStart = cfg.AutoStartBreaks
	default:
		if m.Phase == LongBreak {
			m.Completed = 0
		}
		m.Phase = Focus
		autoStart = cfg.AutoStartFocus
	}
	m.newPhase()
	if autoStart && finished {
		m.CD.Start(now)
	}
}

// Tick moves to the next phase when time is up, with sound + notification.
func (m *Model) Tick(now time.Time) {
	m.DoneToday(now)
	if !m.CD.Check(now) {
		return
	}
	prev := m.Phase
	m.advance(now, true)
	var title, body string
	switch {
	case prev == Focus && m.Phase == LongBreak:
		title = "🍅 Focus done"
		body = fmt.Sprintf("%d rounds done! Take a %d min break", m.env.Cfg.Pomodoro.Rounds, m.env.Cfg.Pomodoro.LongBreak)
	case prev == Focus:
		title = "🍅 Focus done"
		body = fmt.Sprintf("Focus done, take a %d min break", m.env.Cfg.Pomodoro.ShortBreak)
	default:
		title = "🍅 Break over"
		body = fmt.Sprintf("Time to focus (%d min)", m.env.Cfg.Pomodoro.Focus)
	}
	if !m.CD.Active() {
		body += " · press Space to start"
	}
	m.env.Notifier.Chime()
	m.env.Notifier.Notify(title, body, false)
	m.env.Toast(body)
}

// StatusLine is "Focus · Round 2 of 4 · 3 done today".
func (m *Model) StatusLine(now time.Time) string {
	r := m.env.Cfg.Pomodoro.Rounds
	var s string
	if m.Phase == Focus {
		s = fmt.Sprintf("Focus · Round %d of %d", m.Round(), r)
	} else {
		s = fmt.Sprintf("%s · after round %d of %d", m.Phase, m.Round(), r)
	}
	if m.CD.State == countdown.Paused {
		s += " · paused"
	}
	return s + fmt.Sprintf(" · %d done today", m.DoneToday(now))
}

func (m *Model) nextPhaseSummary() string {
	cfg := m.env.Cfg.Pomodoro
	switch m.Phase {
	case Focus:
		if (m.Completed+1)%cfg.Rounds == 0 {
			return fmt.Sprintf("next: %dm long break", cfg.LongBreak)
		}
		return fmt.Sprintf("next: %dm break", cfg.ShortBreak)
	default:
		return fmt.Sprintf("next: %dm focus", cfg.Focus)
	}
}

// roundDots is "● ● ◉ ○": finished rounds filled, current focus outlined.
func (m *Model) roundDots(c *ui.Ctx, col any) string {
	r := m.env.Cfg.Pomodoro.Rounds
	done := m.Completed % r
	if m.Phase == LongBreak {
		done = r
	}
	if r > 12 {
		return ""
	}
	var out []string
	for i := 0; i < r; i++ {
		switch {
		case i < done:
			out = append(out, ui.Fg(col).Render("●"))
		case i == done && m.Phase == Focus:
			out = append(out, ui.Fg(col).Render("◉"))
		default:
			out = append(out, ui.Fg(c.UI.Faint).Render("○"))
		}
	}
	return strings.Join(out, " ")
}

func (m *Model) phaseHeader(c *ui.Ctx, w int, phaseCol any) ui.Block {
	var line string
	if w >= 52 {
		sep := ui.Fg(c.UI.Faint).Render("   ·   ")
		phases := []struct {
			p     Phase
			label string
		}{
			{Focus, "FOCUS"},
			{ShortBreak, "SHORT BREAK"},
			{LongBreak, "LONG BREAK"},
		}
		var segs []string
		for _, item := range phases {
			if item.p == m.Phase {
				sym := "●"
				if m.CD.State == countdown.Paused {
					sym = "‖"
				} else if m.CD.State == countdown.Idle {
					sym = "◉"
				}
				segs = append(segs, c.Badge(sym, item.label, phaseCol, true))
			} else {
				segs = append(segs, ui.Fg(c.UI.Dim).Render(strings.ToLower(item.label)))
			}
		}
		line = strings.Join(segs, sep)
	} else {
		sym := "●"
		if m.CD.State == countdown.Paused {
			sym = "‖"
		} else if m.CD.State == countdown.Idle {
			sym = "◉"
		}
		line = c.Badge(sym, strings.ToUpper(m.Phase.String()), phaseCol, true)
	}
	if m.CD.State == countdown.Paused {
		line += ui.Fg(c.UI.Faint).Render("  ·  ") + ui.Fg(c.UI.Warn).Bold(true).Render("PAUSED")
	}
	return ui.Text(line)
}

// View draws the tab.
func (m *Model) View(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	m.Sync()
	o := ui.LookOptions(m.env.Cfg.Look)
	phaseCol := c.UI.Accent
	if m.Phase != Focus {
		o.Color, o.GradientColor = c.UI.T.Calm, c.UI.T.Calm2
		o.Gradient = o.Gradient && c.UI.T.Calm2 != ""
		phaseCol = c.UI.Calm
	}

	if c.Zen {
		sym := "●"
		if m.CD.State == countdown.Paused {
			sym = "‖"
		} else if m.CD.State == countdown.Idle {
			sym = "◉"
		}
		top := c.Badge(sym, strings.ToUpper(m.Phase.String()), phaseCol, true) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Text).Render(fmt.Sprintf("Round %d of %d", m.Round(), m.env.Cfg.Pomodoro.Rounds))
		if m.CD.State == countdown.Paused {
			top += ui.Fg(c.UI.Faint).Render("  ·  ") + ui.Fg(c.UI.Warn).Bold(true).Render("PAUSED")
		}
		topBlock := ui.Text(top)
		gap := 1
		if h < 10 {
			gap = 0
		}
		big := bigtext.Fit(m.env.Countdown(m.CD.Remaining(now)), o, w, max(1, h-topBlock.H()-gap))
		if gap > 0 {
			return ui.VJoin(ui.Center, topBlock, ui.Spacer(1), ui.Big(big))
		}
		return ui.VJoin(ui.Center, topBlock, ui.Big(big))
	}

	header := m.phaseHeader(c, w, phaseCol)

	r := m.env.Cfg.Pomodoro.Rounds
	info := fmt.Sprintf("Round %d of %d", m.Round(), r)
	if dots := m.roundDots(c, phaseCol); dots != "" {
		info = dots + "   " + ui.Fg(c.UI.Text).Render(info)
	} else {
		info = ui.Fg(c.UI.Text).Render(info)
	}
	info += ui.Fg(c.UI.Faint).Render("  ·  ") + ui.Fg(c.UI.Dim).Render(fmt.Sprintf("%d done today", m.DoneToday(now)))
	if w >= 66 {
		info += ui.Fg(c.UI.Faint).Render("  ·  ") + ui.Fg(c.UI.Dim).Render(m.nextPhaseSummary())
	}

	label := "▶ Start"
	switch m.CD.State {
	case countdown.Running:
		label = "⏸ Pause"
	case countdown.Paused:
		label = "▶ Resume"
	}
	buttons := ui.Flow(w, 1,
		c.Button("pomo-minus", "−1m", ui.Plain, func() tea.Cmd { return m.Add(-time.Minute) }),
		c.Button("start", label, ui.Primary, m.Toggle),
		c.Button("pomo-plus", "+1m", ui.Plain, func() tea.Cmd { return m.Add(time.Minute) }),
		c.Button("skip", "⏭ Skip", ui.Plain, m.Skip),
		c.Button("reset", "↺ Reset", ui.Plain, m.Reset),
	)

	tight := h < 18
	reserve := 5 + buttons.H()
	if !tight {
		reserve += 2
	}
	big := bigtext.Fit(m.env.Countdown(m.CD.Remaining(now)), o, w, max(1, h-reserve))
	bb := ui.Big(big)
	barW := max(14, min(max(bb.W, 28), w-4))
	barCol := phaseCol
	if m.CD.State == countdown.Paused {
		barCol = c.UI.Warn
	}
	bar := c.ProgressBarPct(barW, m.CD.Progress(now), barCol, m.CD.State != countdown.Idle)

	parts := []ui.Block{header}
	if !tight {
		parts = append(parts, ui.Spacer(1))
	}
	parts = append(parts, bb, ui.Spacer(1), bar, ui.Text(info))
	if !tight {
		parts = append(parts, ui.Spacer(1))
	}
	parts = append(parts, buttons)
	return ui.VJoin(ui.Center, parts...)
}
