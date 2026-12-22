package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tickr/internal/bigtext"
	"tickr/internal/config"
	"tickr/internal/countdown"
	"tickr/internal/notify"
	"tickr/internal/theme"
	"tickr/internal/weather"
)

// Env is shared by all screens: settings, state and services provided by the
// root model.
type Env struct {
	Cfg      *config.Config
	State    *config.State
	Notifier *notify.Notifier
	Weather  *weather.Client

	Now        func() time.Time
	Toast      func(msg string)
	SaveConfig func()
	SaveState  func()
	// OpenInput asks the user to type something. submit returns an error
	// message (shown in the dialog) or "" to close it.
	OpenInput func(title, hint, value string, submit func(string) (errMsg string, cmd tea.Cmd))
	// OpenConfirm asks yes/no (default No).
	OpenConfirm func(title, body, yes string, onYes func() tea.Cmd)
	// OpenMessage shows an error or info box.
	OpenMessage func(title, body string)
}

// ClockTime formats a small time ("3:45 PM" / "15:45") the way the clock is
// set up (12/24 hours, leading zero).
func (e *Env) ClockTime(t time.Time, seconds bool) string {
	c := e.Cfg.Clock
	layout := "3:04"
	switch {
	case c.Hour24:
		layout = "15:04"
	case c.LeadingZero:
		layout = "03:04"
	}
	if seconds {
		layout += ":05"
	}
	if !c.Hour24 {
		layout += " PM"
	}
	s := t.Format(layout)
	if c.Hour24 && !c.LeadingZero && len(s) > 1 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

// Countdown formats a remaining time with the leading-zero setting.
func (e *Env) Countdown(d time.Duration) string {
	return countdown.FormatLZ(d, e.Cfg.Clock.LeadingZero)
}

// Ctx carries per-frame drawing state.
type Ctx struct {
	UI    theme.UI
	Hover string
	Focus string
	Zen   bool
}

// Fg is a style with a foreground colour.
func Fg(col any) lipgloss.Style {
	st := lipgloss.NewStyle()
	if cc, ok := col.(interface{ RGBA() (r, g, b, a uint32) }); ok {
		st = st.Foreground(cc)
	}
	return st
}

// ButtonKind changes how a button looks.
type ButtonKind int

const (
	Plain    ButtonKind = iota // a quiet pill
	Selected                   // the chosen option in a group
	Primary                    // the main action
	Danger                     // cancel / destructive
	Subtle                     // low-emphasis pill (e.g. presets while running)
)

// Button draws a clickable, focusable pill: " label " with stable geometry
// across normal, hover, and keyboard-focus states.
func (c *Ctx) Button(id, label string, kind ButtonKind, click func() tea.Cmd) Block {
	return c.ButtonW(id, label, kind, click, nil, nil)
}

// ButtonW is a button that also reacts to the mouse wheel.
func (c *Ctx) ButtonW(id, label string, kind ButtonKind, click, inc, dec func() tea.Cmd) Block {
	u := c.UI
	var st lipgloss.Style
	switch kind {
	case Selected, Primary:
		st = lipgloss.NewStyle().Foreground(u.OnAcc).Background(u.Accent).Bold(true)
	case Danger:
		st = lipgloss.NewStyle().Foreground(u.OnWarn).Background(u.Warn).Bold(true)
	case Subtle:
		st = lipgloss.NewStyle().Foreground(u.Dim)
		if !u.System {
			st = st.Background(u.Hover)
		}
	default: // Plain
		st = lipgloss.NewStyle().Foreground(u.Text)
		if !u.System {
			st = st.Background(u.Hover)
		} else {
			st = st.Background(u.Hover)
		}
	}
	switch {
	case id != "" && id == c.Focus:
		// Reverse works on every terminal, theme, and monochrome/NO_COLOR,
		// and never alters button geometry.
		if kind == Selected || kind == Primary || kind == Danger {
			st = lipgloss.NewStyle().Foreground(u.Text).Reverse(true).Bold(true).Underline(true)
		} else {
			st = lipgloss.NewStyle().Foreground(u.Accent).Reverse(true).Bold(true)
		}
	case id != "" && id == c.Hover:
		switch kind {
		case Selected, Primary, Danger:
			st = st.Underline(true)
		default:
			st = st.Foreground(u.Accent).Bold(true)
		}
	}
	b := Text(st.Render(" " + label + " "))
	return b.WithZone(Zone{ID: id, Focusable: true, Click: click, Inc: inc, Dec: dec})
}

// Link is a clickable text without brackets (tabs, small icons).
func (c *Ctx) Link(id, text string, st lipgloss.Style, focusable bool, click func() tea.Cmd) Block {
	switch {
	case id == c.Focus && focusable:
		st = lipgloss.NewStyle().Background(c.UI.Accent).Foreground(c.UI.OnAcc).Bold(true)
	case id == c.Hover:
		st = st.Foreground(c.UI.Accent)
	}
	return Text(st.Render(text)).WithZone(Zone{ID: id, Focusable: focusable, Click: click})
}

// Dim renders faint helper text.
func (c *Ctx) Dim(s string) Block { return Text(lipgloss.NewStyle().Foreground(c.UI.Dim).Render(s)) }

// Faint renders ultra-quiet structural text.
func (c *Ctx) Faint(s string) Block { return Text(lipgloss.NewStyle().Foreground(c.UI.Faint).Render(s)) }

// Plain renders normal text.
func (c *Ctx) Plain(s string) Block { return Text(lipgloss.NewStyle().Foreground(c.UI.Text).Render(s)) }

// Accent renders accent text.
func (c *Ctx) Accent(s string) Block {
	return Text(lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true).Render(s))
}

// Warn renders warning text.
func (c *Ctx) Warn(s string) Block {
	return Text(lipgloss.NewStyle().Foreground(c.UI.Warn).Bold(true).Render(s))
}

// Rule draws a faint horizontal hairline of width w.
func (c *Ctx) Rule(w int) Block {
	if w < 1 {
		return Empty(0, 1)
	}
	return Text(lipgloss.NewStyle().Foreground(c.UI.Faint).Render(strings.Repeat("─", w)))
}

// Badge renders a semantic status badge ("● RUNNING", "‖ PAUSED", "○ READY").
// Always pairs a symbol with text so meaning survives NO_COLOR / monochrome.
func (c *Ctx) Badge(symbol, label string, col any, bold bool) string {
	st := Fg(col)
	if bold {
		st = st.Bold(true)
	}
	return st.Render(symbol + " " + label)
}

// Big wraps a bigtext result as a block.
func Big(r bigtext.Result) Block {
	return Block{Lines: append([]string(nil), r.Lines...), W: r.W}
}

// LookOptions converts look settings to big-text options.
func LookOptions(l config.Look) bigtext.Options {
	return bigtext.Options{
		Font: l.Font, Color: l.Color, Gradient: l.Gradient, GradientColor: l.GradientColor,
		Direction: l.GradientDirection, Shadow: l.Shadow, ShadowX: l.ShadowX, ShadowY: l.ShadowY,
		ShadowStyle: l.ShadowStyle, Scale: l.Scale, Spacing: l.CharSpacing,
	}
}

// ProgressBar draws an accessible, monochrome-safe track of width w:
// heavy line (━) for completed progress, light hairline (─) for remaining track.
func (c *Ctx) ProgressBar(w int, p float64, col any) Block {
	if w < 1 {
		return Empty(0, 1)
	}
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	n := int(p*float64(w) + 0.5)
	n = max(0, min(w, n))
	done := Fg(col).Render(strings.Repeat("━", n))
	rest := lipgloss.NewStyle().Foreground(c.UI.Faint).Render(strings.Repeat("─", w-n))
	return Text(done + rest)
}

// ProgressBarPct draws a progress track with a compact right-aligned percentage.
func (c *Ctx) ProgressBarPct(w int, p float64, col any, showPct bool) Block {
	if !showPct || w < 10 {
		return c.ProgressBar(w, p, col)
	}
	pct := int(max(0, min(1, p))*100 + 0.5)
	label := lipgloss.NewStyle().Foreground(c.UI.Dim).Render(fmt.Sprintf(" %3d%%", pct))
	bar := c.ProgressBar(w-5, p, col)
	return HJoin(0, bar, Text(label))
}

// Spacer is an empty block of h lines.
func Spacer(h int) Block { return Empty(0, h) }
