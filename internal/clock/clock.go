// Package clock draws the Clock tab: the big time plus day, date, week and
// weather lines.
package clock

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"tickr/internal/bigtext"
	"tickr/internal/ui"
)

// Model is the clock tab. WeatherLine is provided by the root model.
type Model struct {
	env         *ui.Env
	WeatherLine func(now time.Time) (text string, dim bool)
}

// New makes the clock tab.
func New(env *ui.Env) *Model { return &Model{env: env} }

// TimeText returns the big text and the AM/PM marker ("" in 24h mode).
// leadingZero gives 09:05 instead of 9:05.
func TimeText(now time.Time, hour24, seconds, leadingZero bool) (string, string) {
	var layout, ampm string
	switch {
	case hour24:
		layout = "15:04"
	case leadingZero:
		layout, ampm = "03:04", now.Format("PM")
	default:
		layout, ampm = "3:04", now.Format("PM")
	}
	if seconds {
		layout += ":05"
	}
	text := now.Format(layout)
	if hour24 && !leadingZero && len(text) > 1 && text[0] == '0' {
		text = text[1:]
	}
	return text, ampm
}

// InfoLine is "Wednesday · 11 November 2026 · Week 46" for the enabled parts.
func (m *Model) InfoLine(now time.Time) string {
	c := m.env.Cfg.Clock
	var parts []string
	if c.ShowDay {
		parts = append(parts, now.Format("Monday"))
	}
	if c.ShowDate {
		parts = append(parts, now.Format(c.DateFormat))
	}
	if c.ShowWeek {
		_, wk := now.ISOWeek()
		parts = append(parts, fmt.Sprintf("Week %d", wk))
	}
	return strings.Join(parts, " · ")
}

// styledInfo is InfoLine with the day bold, the date crisp, the week dim and
// faint dots.
func (m *Model) styledInfo(c *ui.Ctx, now time.Time) string {
	cc := m.env.Cfg.Clock
	var parts []string
	if cc.ShowDay {
		parts = append(parts, ui.Fg(c.UI.Text).Bold(true).Render(now.Format("Monday")))
	}
	if cc.ShowDate {
		parts = append(parts, ui.Fg(c.UI.Text).Render(now.Format(cc.DateFormat)))
	}
	if cc.ShowWeek {
		_, wk := now.ISOWeek()
		parts = append(parts, ui.Fg(c.UI.Dim).Render(fmt.Sprintf("Week %d", wk)))
	}
	return strings.Join(parts, ui.Fg(c.UI.Faint).Render(" · "))
}

// styledWeather formats a weather line with typographic emphasis on the
// temperature/icon while keeping the city and stale suffix calm.
func styledWeather(c *ui.Ctx, t string, dim bool) ui.Block {
	if dim {
		return c.Dim(t)
	}
	// Format from app/weather.go: "<icon> <temp>°C  <desc> · <city>"
	if left, city, ok := strings.Cut(t, " · "); ok {
		if temp, desc, ok2 := strings.Cut(left, "  "); ok2 {
			s := ui.Fg(c.UI.Accent).Bold(true).Render(temp) +
				"  " + ui.Fg(c.UI.Text).Render(desc) +
				ui.Fg(c.UI.Faint).Render(" · ") +
				ui.Fg(c.UI.Dim).Render(city)
			return ui.Text(s)
		}
	}
	return c.Plain(t)
}

// View draws the tab in a w×h area.
func (m *Model) View(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	return m.Render(c, w, h, now, ui.LookOptions(m.env.Cfg.Look))
}

// Render draws the clock with explicit look options (used by the Customize
// preview).
func (m *Model) Render(c *ui.Ctx, w, h int, now time.Time, o bigtext.Options) ui.Block {
	cfg := m.env.Cfg
	text, ampm := TimeText(now, cfg.Clock.Hour24, cfg.Clock.Seconds, cfg.Clock.LeadingZero)
	var lines []ui.Block
	if info := m.styledInfo(c, now); info != "" {
		lines = append(lines, ui.Text(info))
	}
	if cfg.Clock.ShowWeather && m.WeatherLine != nil {
		if t, dim := m.WeatherLine(now); t != "" {
			lines = append(lines, styledWeather(c, t, dim))
		}
	}
	reserve := len(lines)
	if reserve > 0 {
		reserve++ // gap or rule
	}
	amW := 0
	if ampm != "" {
		amW = 5 // gap + pill/marker
	}
	big := bigtext.Fit(text, o, max(1, w-amW), max(1, h-reserve))
	bb := ui.Big(big)
	if ampm != "" {
		markerSt := lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true)
		if !c.UI.System {
			markerSt = markerSt.Background(c.UI.Hover)
		}
		marker := ui.Text(markerSt.Render(" " + ampm + " "))
		// Align the AM/PM badge cleanly near the top-right of tall digits,
		// or inline when falling back to plain text.
		if bb.H() > 2 {
			col := ui.VJoin(ui.Start, marker, ui.Empty(marker.W, bb.H()-1))
			bb = ui.HJoin(1, bb, col)
		} else {
			bb = ui.HJoin(1, bb, marker)
		}
	}
	align := ui.AlignOf(cfg.Look.Align)
	parts := []ui.Block{bb}
	if len(lines) > 0 {
		// Use a subtle hairline rule when vertical space allows so the hero
		// time and editorial metadata breathe without shrinking the digits.
		if h >= bb.H()+len(lines)+3 && bb.H() >= 4 {
			metaW := 0
			for _, l := range lines {
				metaW = max(metaW, l.W)
			}
			ruleW := min(w, max(min(bb.W, metaW), min(24, w)))
			parts = append(parts, ui.Spacer(1), c.Rule(ruleW))
		} else {
			parts = append(parts, ui.Spacer(1))
		}
		parts = append(parts, lines...)
	}
	return ui.VJoin(align, parts...)
}
