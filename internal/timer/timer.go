// Package timer is the Timer tab: a countdown with presets.
package timer

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/bigtext"
	"tickr/internal/countdown"
	"tickr/internal/ui"
)

// Presets in minutes.
var Presets = []int{1, 5, 10, 15, 25, 45, 60}

// Model is the timer tab.
type Model struct {
	env        *ui.Env
	CD         countdown.Countdown
	flashUntil time.Time
}

// New makes a 10-minute timer.
func New(env *ui.Env) *Model {
	return &Model{env: env, CD: countdown.New(10 * time.Minute)}
}

// Running reports a running or paused countdown.
func (m *Model) Running() bool { return m.CD.Active() }

// Toggle starts, pauses or resumes.
func (m *Model) Toggle() tea.Cmd {
	m.StopFlash()
	if m.CD.Total <= 0 {
		m.env.Toast("Set a time first")
		return nil
	}
	m.CD.Toggle(m.env.Now())
	return nil
}

// Reset stops and restores the set time.
func (m *Model) Reset() tea.Cmd {
	m.StopFlash()
	m.CD.Reset()
	return nil
}

// Add changes the time by d.
func (m *Model) Add(d time.Duration) tea.Cmd {
	m.StopFlash()
	if m.CD.State == countdown.Done {
		m.CD.Reset()
	}
	m.CD.Add(d, m.env.Now())
	return nil
}

// SetPreset sets the timer to minutes (stops a running one).
func (m *Model) SetPreset(minutes int) tea.Cmd {
	m.StopFlash()
	m.CD.Set(time.Duration(minutes) * time.Minute)
	return nil
}

// Edit asks for a typed duration.
func (m *Model) Edit() tea.Cmd {
	m.StopFlash()
	m.env.OpenInput("Set timer", "Examples: 90 (minutes) · 1:30 (m:ss) · 1h20m", "", func(s string) (string, tea.Cmd) {
		d, err := countdown.ParseDuration(s)
		if err != nil {
			return err.Error(), nil
		}
		if d > 99*time.Hour {
			return "That is too long (max 99 hours)", nil
		}
		m.CD.Set(d)
		return "", nil
	})
	return nil
}

// StartWith sets and starts a timer (used by --timer).
func (m *Model) StartWith(d time.Duration) {
	m.CD.Set(d)
	m.CD.Start(m.env.Now())
}

// Flashing reports whether the finish flash is on.
func (m *Model) Flashing(now time.Time) bool { return now.Before(m.flashUntil) }

// StopFlash ends the finish flash.
func (m *Model) StopFlash() { m.flashUntil = time.Time{} }

// Tick checks for the end of the countdown.
func (m *Model) Tick(now time.Time) {
	if m.CD.Check(now) {
		m.flashUntil = now.Add(8 * time.Second)
		m.env.Notifier.Chime()
		m.env.Notifier.Notify("⏱ Timer done", fmt.Sprintf("Timer done (%s)", countdown.Format(m.CD.Total)), false)
	}
}

// View draws the tab.
func (m *Model) View(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	rem := m.CD.Remaining(now)
	if m.CD.State == countdown.Done {
		rem = 0
	}
	text := m.env.Countdown(rem)
	o := ui.LookOptions(m.env.Cfg.Look)
	if m.Flashing(now) && (now.UnixMilli()/400)%2 == 0 {
		o.Color, o.Gradient = c.UI.T.FG, false
	}
	idle := m.CD.State == countdown.Idle || m.CD.State == countdown.Done

	var status ui.Block
	switch m.CD.State {
	case countdown.Running:
		// now + remaining: the timer pauses while the computer is suspended,
		// so the end time moves on after a resume.
		endAt := m.env.ClockTime(now.Round(0).Add(rem), true)
		status = ui.Text(c.Badge("●", "RUNNING", c.UI.Accent, true) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Dim).Render("ends at "+endAt))
	case countdown.Paused:
		status = ui.Text(c.Badge("‖", "PAUSED", c.UI.Warn, true) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Dim).Render("Space to resume"))
	case countdown.Done:
		status = ui.Text(c.Badge("✓", "DONE", c.UI.Accent, true) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Dim).Render(countdown.Format(m.CD.Total)+" elapsed"))
	default:
		status = ui.Text(c.Badge("○", "TIMER", c.UI.Dim, false) +
			ui.Fg(c.UI.Faint).Render("  ·  ") +
			ui.Fg(c.UI.Dim).Render("ready"))
	}

	if c.Zen {
		gap := 1
		if h < 10 {
			gap = 0
		}
		big := bigtext.Fit(text, o, w, max(1, h-status.H()-gap))
		bb := ui.Big(big)
		if idle {
			bb.Zones = append(bb.Zones, digitZones(text, big, m)...)
		}
		if gap > 0 {
			return ui.VJoin(ui.Center, status, ui.Spacer(1), bb)
		}
		return ui.VJoin(ui.Center, status, bb)
	}

	var presets []ui.Block
	for _, p := range Presets {
		p := p
		kind := ui.Plain
		if !idle {
			kind = ui.Subtle
		} else if m.CD.Total == time.Duration(p)*time.Minute {
			kind = ui.Selected
		}
		presets = append(presets, c.Button(fmt.Sprintf("preset-%d", p), fmt.Sprintf("%dm", p), kind,
			func() tea.Cmd { return m.SetPreset(p) }))
	}
	presetRow := ui.Flow(w, 1, presets...)

	startLabel := "▶ Start"
	switch m.CD.State {
	case countdown.Running:
		startLabel = "⏸ Pause"
	case countdown.Paused:
		startLabel = "▶ Resume"
	}
	controls := ui.Flow(w, 1,
		c.Button("minus", "−1m", ui.Plain, func() tea.Cmd { return m.Add(-time.Minute) }),
		c.Button("start", startLabel, ui.Primary, m.Toggle),
		c.Button("plus", "+1m", ui.Plain, func() tea.Cmd { return m.Add(time.Minute) }),
		c.Button("reset", "↺ Reset", ui.Plain, m.Reset),
		c.Button("edit", "✎ Type", ui.Plain, m.Edit),
	)

	// Compact spacing on short terminals so big digits stay as large as possible.
	tight := h < 18
	gap := 1
	if tight {
		gap = 0
	}
	reserve := status.H() + 1 + 1 + presetRow.H() + controls.H() + gap*3
	big := bigtext.Fit(text, o, w, max(1, h-reserve))
	bb := ui.Big(big)
	if idle {
		bb.Zones = append(bb.Zones, digitZones(text, big, m)...)
	}
	barW := max(14, min(max(bb.W, 28), w-4))
	barCol := c.UI.Accent
	if m.CD.State == countdown.Paused {
		barCol = c.UI.Warn
	}
	bar := c.ProgressBarPct(barW, m.CD.Progress(now), barCol, m.CD.State != countdown.Idle)

	parts := []ui.Block{status}
	if !tight {
		parts = append(parts, ui.Spacer(1))
	}
	parts = append(parts, bb, ui.Spacer(1), bar)
	if !tight {
		parts = append(parts, ui.Spacer(1))
	}
	parts = append(parts, controls)
	if !tight {
		parts = append(parts, ui.Spacer(1))
	}
	parts = append(parts, presetRow)
	return ui.VJoin(ui.Center, parts...)
}

// digitZones lets the mouse wheel change hours, minutes or seconds.
func digitZones(text string, r bigtext.Result, m *Model) []ui.Zone {
	parts := strings.Split(text, ":")
	units := []time.Duration{time.Minute, 5 * time.Second}
	ids := []string{"digits-min", "digits-sec"}
	if len(parts) == 3 {
		units = []time.Duration{time.Hour, time.Minute, 5 * time.Second}
		ids = []string{"digits-hour", "digits-min", "digits-sec"}
	}
	var zs []ui.Zone
	i := 0
	for pi, p := range parts {
		n := len([]rune(p))
		if i+n-1 >= len(r.Spans) {
			break
		}
		x0, x1 := r.Spans[i][0], r.Spans[i+n-1][1]
		u := units[pi]
		zs = append(zs, ui.Zone{ID: ids[pi], X: x0, Y: 0, W: x1 - x0, H: r.H,
			Inc: func() tea.Cmd { return m.Add(u) }, Dec: func() tea.Cmd { return m.Add(-u) }})
		i += n + 1
	}
	return zs
}
