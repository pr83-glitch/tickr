package app

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/systimer"
)

// Scope says where a key binding works.
type Scope int

const (
	ScopeGlobal Scope = iota
	ScopeTimer
	ScopePomodoro
	ScopeSystem
	ScopeCustomize
)

func (s Scope) String() string {
	return [...]string{"Everywhere (also in zen)", "Timer", "Pomodoro", "System timer", "Customize"}[s]
}

// Binding is one row of the key table. The help screen and the key bar are
// generated from this table, so they always match the real keys.
type Binding struct {
	Keys   []string
	Label  string // what the user sees for the keys, e.g. "1-4"
	Help   string
	Short  string // key-bar text ("" = not on the key bar)
	Scope  Scope
	Action func(m *Model) tea.Cmd
}

func toggle(name string, get func(m *Model) *bool) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		p := get(m)
		*p = !*p
		if *p {
			m.toast(name + " shown")
		} else {
			m.toast(name + " hidden")
		}
		m.saveConfig()
		if name == "Weather" && *p {
			return m.weatherCmd(true)
		}
		return nil
	}
}

// Bindings is the single key table.
var Bindings = []Binding{
	// global
	{Keys: []string{"alt+1", "alt+2", "alt+3", "alt+4"}, Label: "Alt+1-4", Help: "Clock / System / Pomodoro / Timer", Short: "tabs", Scope: ScopeGlobal,
		Action: nil /* handled by number */},
	{Keys: []string{"[", "]"}, Label: "[ ]", Help: "Previous / next tab", Scope: ScopeGlobal, Action: nil},
	{Keys: []string{"tab", "shift+tab"}, Label: "Tab / Shift+Tab", Help: "Next / previous button", Scope: ScopeGlobal, Action: nil},
	{Keys: []string{"left", "right", "up", "down"}, Label: "← ↑ ↓ →", Help: "Move between buttons", Scope: ScopeGlobal, Action: nil},
	{Keys: []string{"enter"}, Label: "Enter", Help: "Press the highlighted button", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd { return m.pressFocused() }},
	{Keys: []string{"esc"}, Label: "Esc", Help: "Back / close / leave zen", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd { return m.escape() }},
	{Keys: []string{"z"}, Label: "z", Help: "Zen mode on/off (only the content)", Short: "zen", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd {
			m.zen = !m.zen
			if m.zen && m.customizing {
				m.setCustomize(false)
			}
			m.focus = ""
			return nil
		}},
	{Keys: []string{"d"}, Label: "d", Help: "Show/hide day", Short: "day", Scope: ScopeGlobal,
		Action: toggle("Day", func(m *Model) *bool { return &m.cfg.Clock.ShowDay })},
	{Keys: []string{"t"}, Label: "t", Help: "Show/hide date", Short: "date", Scope: ScopeGlobal,
		Action: toggle("Date", func(m *Model) *bool { return &m.cfg.Clock.ShowDate })},
	{Keys: []string{"k"}, Label: "k", Help: "Show/hide week number", Short: "week", Scope: ScopeGlobal,
		Action: toggle("Week", func(m *Model) *bool { return &m.cfg.Clock.ShowWeek })},
	{Keys: []string{"w"}, Label: "w", Help: "Show/hide weather", Short: "weather", Scope: ScopeGlobal,
		Action: toggle("Weather", func(m *Model) *bool { return &m.cfg.Clock.ShowWeather })},
	{Keys: []string{"s"}, Label: "s", Help: "Show/hide seconds", Short: "secs", Scope: ScopeGlobal,
		Action: toggle("Seconds", func(m *Model) *bool { return &m.cfg.Clock.Seconds })},
	{Keys: []string{"b"}, Label: "b", Help: "Show/hide background", Short: "bg", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd { return m.toggleBackground() }},
	{Keys: []string{"c"}, Label: "c", Help: "Customize (look, clock, weather, …)", Short: "customize", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd { m.setCustomize(!m.customizing); return nil }},
	{Keys: []string{"?"}, Label: "?", Help: "This help", Short: "help", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd { m.help = !m.help; m.helpScroll = 0; return nil }},
	{Keys: []string{"q", "ctrl+c"}, Label: "q / Ctrl+C", Help: "Quit (asks if a timer is running)", Short: "quit", Scope: ScopeGlobal,
		Action: func(m *Model) tea.Cmd { return m.quit() }},

	// timer
	{Keys: []string{"space"}, Label: "Space", Help: "Start / pause / resume", Short: "start/pause", Scope: ScopeTimer,
		Action: func(m *Model) tea.Cmd { return m.timer.Toggle() }},
	{Keys: []string{"r"}, Label: "r", Help: "Reset", Short: "reset", Scope: ScopeTimer,
		Action: func(m *Model) tea.Cmd { return m.timer.Reset() }},
	{Keys: []string{"+", "="}, Label: "+", Help: "Add 1 minute", Short: "±1 min", Scope: ScopeTimer,
		Action: func(m *Model) tea.Cmd { return m.timer.Add(time.Minute) }},
	{Keys: []string{"-"}, Label: "-", Help: "Remove 1 minute", Scope: ScopeTimer,
		Action: func(m *Model) tea.Cmd { return m.timer.Add(-time.Minute) }},
	{Keys: []string{"e"}, Label: "e", Help: "Type a time (90, 1:30, 1h20m)", Short: "type", Scope: ScopeTimer,
		Action: func(m *Model) tea.Cmd { return m.timer.Edit() }},

	// pomodoro
	{Keys: []string{"space"}, Label: "Space", Help: "Start / pause / resume", Short: "start/pause", Scope: ScopePomodoro,
		Action: func(m *Model) tea.Cmd { return m.pomo.Toggle() }},
	{Keys: []string{"n"}, Label: "n", Help: "Skip to the next phase", Short: "skip", Scope: ScopePomodoro,
		Action: func(m *Model) tea.Cmd { return m.pomo.Skip() }},
	{Keys: []string{"r"}, Label: "r", Help: "Reset to focus round 1", Short: "reset", Scope: ScopePomodoro,
		Action: func(m *Model) tea.Cmd { return m.pomo.Reset() }},
	{Keys: []string{"+", "="}, Label: "+", Help: "Add 1 minute to this phase", Short: "±1 min", Scope: ScopePomodoro,
		Action: func(m *Model) tea.Cmd { return m.pomo.Add(time.Minute) }},
	{Keys: []string{"-"}, Label: "-", Help: "Remove 1 minute from this phase", Scope: ScopePomodoro,
		Action: func(m *Model) tea.Cmd { return m.pomo.Add(-time.Minute) }},

	// system
	{Keys: []string{"1", "2", "3", "4", "5"}, Label: "1-4", Help: "Log out / Suspend / Reboot / Shutdown (5: Hibernate, if supported)", Short: "action", Scope: ScopeSystem,
		Action: nil /* handled by number */},
	{Keys: []string{"space"}, Label: "Space", Help: "Start (asks first)", Short: "start", Scope: ScopeSystem,
		Action: func(m *Model) tea.Cmd { return m.sys.Arm() }},
	{Keys: []string{"r"}, Label: "r", Help: "Cancel the scheduled action", Short: "cancel", Scope: ScopeSystem,
		Action: func(m *Model) tea.Cmd { return m.sys.Cancel() }},
	{Keys: []string{"+", "="}, Label: "+", Help: "5 minutes later", Short: "±5 min", Scope: ScopeSystem,
		Action: func(m *Model) tea.Cmd { return m.sys.Add(systimer.Step) }},
	{Keys: []string{"-"}, Label: "-", Help: "5 minutes sooner", Scope: ScopeSystem,
		Action: func(m *Model) tea.Cmd { return m.sys.Add(-systimer.Step) }},
	{Keys: []string{"e"}, Label: "e", Help: "Type minutes or a time (23:30)", Short: "type", Scope: ScopeSystem,
		Action: func(m *Model) tea.Cmd { return m.sys.Edit() }},

	// customize (these win over the global keys while Customize is open)
	{Keys: []string{"up", "k"}, Label: "↑ / k", Help: "Previous setting", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Move(-1) }},
	{Keys: []string{"down", "j"}, Label: "↓ / j", Help: "Next setting", Short: "move", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Move(1) }},
	{Keys: []string{"pgup"}, Label: "PgUp", Help: "Up a page", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Move(-10) }},
	{Keys: []string{"pgdown"}, Label: "PgDn", Help: "Down a page", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Move(10) }},
	{Keys: []string{"left", "h"}, Label: "← / h", Help: "Change value (back) · gallery: left", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Change(-1) }},
	{Keys: []string{"right", "l"}, Label: "→ / l", Help: "Change value (forward)", Short: "change", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Change(1) }},
	{Keys: []string{"tab"}, Label: "Tab", Help: "Next section", Short: "section", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.NextSection(1) }},
	{Keys: []string{"shift+tab"}, Label: "Shift+Tab", Help: "Previous section", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.NextSection(-1) }},
	{Keys: []string{"enter"}, Label: "Enter", Help: "Open the font gallery or city search / type a value / use the font", Short: "open", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Enter() }},
	{Keys: []string{"/"}, Label: "/", Help: "Font gallery (type to search it)", Short: "fonts", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Search() }},
	{Keys: []string{"R"}, Label: "R", Help: "Random style", Short: "random", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd { return m.cust.Random() }},
	{Keys: []string{"esc"}, Label: "Esc", Help: "Clear the search / close the gallery / close Customize (saved)", Short: "close", Scope: ScopeCustomize,
		Action: func(m *Model) tea.Cmd {
			if !m.cust.Escape() {
				m.setCustomize(false)
			}
			return nil
		}},
}

// MouseHelp lines for the help screen.
var MouseHelp = []string{
	"Click: tabs, buttons, presets, options, sections, font tiles, ‹ › arrows",
	"Click a selected font tile (or list item) again to use it",
	"Wheel: change the value under the pointer (digits, minutes, settings)",
	"Double-click anywhere: leave zen mode",
}

// lookup finds the binding for key in scope.
func lookup(scope Scope, key string) *Binding {
	for i := range Bindings {
		b := &Bindings[i]
		if b.Scope != scope {
			continue
		}
		for _, k := range b.Keys {
			if k == key {
				return b
			}
		}
	}
	return nil
}
