// Package customize is the settings studio with a live clock preview, a font
// gallery and a city search.
package customize

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tickr/internal/background"
	"tickr/internal/bigtext"
	"tickr/internal/config"
	"tickr/internal/theme"
	"tickr/internal/ui"
	"tickr/internal/weather"
)

// Preview draws the clock for the preview pane.
type Preview func(c *ui.Ctx, w, h int, now time.Time, o bigtext.Options) ui.Block

type row struct {
	section string
	label   string
	value   func() string
	change  func(dir int) // nil: no ‹ › (an action row)
	enter   func() tea.Cmd
	help    string // one line shown under the settings for the selected row
	opens   bool   // Enter / → open a picker (drawn with ›, not ‹ ›)
}

// Model is the customize panel.
type Model struct {
	env     *ui.Env
	Preview Preview
	rows    []row
	sel     int
	scroll  int
	rnd     *rand.Rand

	picker         *list // font gallery, theme popup, or city results
	pendingRefresh bool
	// previewFont is the saved font while the font picker shows others;
	// ForSave writes it instead of the one being previewed.
	previewFont string
	// previewLook restores theme/clock colours when cancelling the theme popup.
	previewLook *config.Look
	fontPicked  bool       // a font was chosen since the last save
	waiting     *CitiesMsg // city results held back while another picker is open
}

// list is a searchable pick list: the font gallery (grid), the theme popup
// menu (popup), or the city results. Typing always filters it.
type list struct {
	title    string
	items    []string
	labels   []string
	filter   ui.Input
	sel      int
	scroll   int      // first visible line (list) or tile row (grid)
	grid     bool     // draw as a gallery of font samples
	popup    bool     // draw as a floating popup menu (e.g. theme picker)
	cols     int      // tiles per row in the last drawn gallery
	current  string   // the item in use before the list opened (marked ✓)
	groups   []string // group tabs (font gallery: Built-in, Custom)
	groupOf  []int    // group of each item
	group    int      // shown group
	onMove   func(item string)
	onPick   func(item string)
	onCancel func()
	render   func(c *ui.Ctx, idx int, selected bool, w int) string
}

func (l *list) visible() []int {
	var out []int
	f := strings.ToLower(l.filter.Value)
	for i, lab := range l.labels {
		if l.groups != nil && l.groupOf[i] != l.group {
			continue
		}
		if f == "" || strings.Contains(strings.ToLower(lab), f) {
			out = append(out, i)
		}
	}
	return out
}

// pos is the place of the selected item among the visible ones (or 0).
func (l *list) pos(vis []int) int {
	for i, idx := range vis {
		if idx == l.sel {
			return i
		}
	}
	return 0
}

// step moves the selection by d visible items.
func (l *list) step(d int) {
	vis := l.visible()
	if len(vis) == 0 {
		return
	}
	p := max(0, min(len(vis)-1, l.pos(vis)+d))
	l.sel = vis[p]
	l.onMove(l.items[l.sel])
}

// groupCount is how many items of group g match the search.
func (l *list) groupCount(g int) int {
	cur := l.group
	l.group = g
	n := len(l.visible())
	l.group = cur
	return n
}

// setGroup shows group g, keeping the selection if it is in that group.
func (l *list) setGroup(g int) {
	if l.groups == nil {
		return
	}
	l.group = (g%len(l.groups) + len(l.groups)) % len(l.groups)
	l.scroll = 0
	l.refilter()
}

// refilter keeps the selection if it still matches, else picks the first.
func (l *list) refilter() {
	vis := l.visible()
	if len(vis) == 0 {
		return
	}
	if slices.Contains(vis, l.sel) {
		return
	}
	l.sel = vis[0]
	l.onMove(l.items[l.sel])
}

// CitiesMsg carries city search results.
type CitiesMsg struct {
	Query  string
	Places []weather.Place
	Err    error
}

// New builds the panel.
func New(env *ui.Env, preview Preview) *Model {
	m := &Model{env: env, Preview: preview, rnd: rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 7))}
	m.build()
	return m
}

func onOff(b bool) string {
	if b {
		return "● On"
	}
	return "○ Off"
}

func cycle[T comparable](list []T, cur T, dir int) T {
	idx := 0
	for i, v := range list {
		if v == cur {
			idx = i
		}
	}
	return list[((idx+dir)%len(list)+len(list))%len(list)]
}

func (m *Model) save() { m.env.SaveConfig() }

// themeSwatch renders a compact 3-dot palette preview for a theme.
func themeSwatch(t theme.Theme) string {
	cols := []string{t.Acc, t.Clock, t.Calm}
	if t.Gradient != "" {
		cols[2] = t.Gradient
	}
	var b strings.Builder
	for _, col := range cols {
		b.WriteString(lipgloss.NewStyle().Foreground(theme.Color(col)).Render("●"))
	}
	return b.String()
}

func (m *Model) build() {
	c := m.env.Cfg
	L := &c.Look
	toggle := func(p *bool) func(int) {
		return func(int) {
			*p = !*p
			m.save()
		}
	}
	intRange := func(p *int, lo, hi int) func(int) {
		return func(d int) {
			*p = max(lo, min(hi, *p+d))
			m.save()
		}
	}
	// Colour rows cycle through "" (terminal text / theme accent) and the
	// palette; Enter lets you type any colour.
	colorRow := func(p *string, title, emptyName string) (func(int), func() tea.Cmd) {
		change := func(d int) {
			vals := make([]string, 0, len(theme.Palette)+1)
			vals = append(vals, "")
			for _, sw := range theme.Palette {
				vals = append(vals, sw.Value)
			}
			i := slices.IndexFunc(vals, func(v string) bool { return strings.EqualFold(v, *p) })
			if i < 0 {
				i = 0
			}
			*p = vals[((i+d)%len(vals)+len(vals))%len(vals)]
			m.save()
		}
		enter := func() tea.Cmd {
			hint := "Type #RRGGBB, ansi:0–15, or leave empty for " + strings.ToLower(emptyName) + " (‹ › cycles the palette)"
			m.env.OpenInput(title, hint, *p, func(s string) (string, tea.Cmd) {
				s = strings.ToLower(strings.TrimSpace(s))
				if s != "" && !strings.HasPrefix(s, "#") && !strings.HasPrefix(s, "ansi:") {
					s = "#" + s
				}
				if !config.ValidColor(s) {
					return "Use #RRGGBB (like #F5A623) or ansi:0 to ansi:15", nil
				}
				if strings.HasPrefix(s, "#") {
					s = strings.ToUpper(s)
				}
				*p = s
				m.save()
				return "", nil
			})
			return nil
		}
		return change, enter
	}
	colorVal := func(p *string, emptyName string) func() string {
		return func() string {
			if *p == "" {
				return emptyName
			}
			return lipgloss.NewStyle().Foreground(theme.Color(*p)).Render("██") + " " + theme.NameOf(*p)
		}
	}
	mins := func(n int) string { return fmt.Sprintf("%d min", n) }

	colChange, colEnter := colorRow(&L.Color, "Clock colour", "Terminal text")
	gChange, gEnter := colorRow(&L.GradientColor, "Gradient colour", "Terminal text")
	aChange, aEnter := colorRow(&L.Accent, "Accent colour", "Theme accent")
	bgChange, bgEnter := colorRow(&L.BackgroundColor, "Background colour", "Clock colour (dim)")

	onOffEx := func(b bool, on, off string) string {
		if b {
			return "● On · " + on
		}
		return "○ Off · " + off
	}

	m.rows = []row{
		{section: "Style", label: "Theme", value: func() string {
			t := theme.ByName(L.Theme)
			return themeSwatch(t) + " " + t.Label
		}, change: func(int) { m.openThemePicker() }, enter: m.openThemePicker, opens: true,
			help: "Enter opens the theme menu with live preview."},
		{section: "Style", label: "Font", value: func() string { return L.Font }, change: func(int) { m.openFontPicker() },
			enter: m.openFontPicker, opens: true, help: "Enter opens the font gallery (or press / anywhere in Customize)."},
		{section: "Style", label: "Colour", value: colorVal(&L.Color, "Terminal text"), change: colChange, enter: colEnter,
			help: "←→ cycles the palette · Enter types #RRGGBB or ansi:0–15."},
		{section: "Style", label: "Gradient", value: func() string { return onOff(L.Gradient) }, change: toggle(&L.Gradient),
			help: "Blend the clock from Colour into Gradient colour."},
		{section: "Style", label: "Gradient colour", value: colorVal(&L.GradientColor, "Terminal text"), change: gChange, enter: gEnter,
			help: "←→ cycles the palette · Enter types a colour."},
		{section: "Style", label: "Gradient direction", value: func() string { return L.GradientDirection }, change: func(d int) {
			L.GradientDirection = cycle(config.Directions, L.GradientDirection, d)
			m.save()
		}},
		{section: "Style", label: "Accent colour", value: colorVal(&L.Accent, "Theme accent"), change: aChange, enter: aEnter,
			help: "Colour of tabs, buttons and highlights."},
		{section: "Style", label: "Background", value: func() string { return background.LabelOf(L.Background) }, change: func(d int) {
			L.Background = cycle(background.Names(), L.Background, d)
			m.save()
		}, help: "Atmospheric backdrop behind the clock and timers (Off disables it)."},
		{section: "Style", label: "Background colour", value: colorVal(&L.BackgroundColor, "Clock colour (dim)"), change: bgChange, enter: bgEnter,
			help: "←→ cycles the palette · Enter types a colour · empty uses a dimmer clock colour."},
		{section: "Style", label: "Random style", value: func() string { return "R ↵" }, enter: m.Random,
			help: "Random colours, gradient and shadow (also R)."},

		{section: "Shape", label: "Size", value: func() string { return fmt.Sprintf("%g×", L.Scale) }, change: func(d int) {
			// no wrap-around for size
			for i, s := range config.Scales {
				if s == L.Scale {
					L.Scale = config.Scales[max(0, min(len(config.Scales)-1, i+d))]
					break
				}
			}
			m.save()
		}, help: "Largest size; the clock shrinks by itself when the window is small."},
		{section: "Shape", label: "Character spacing", value: func() string { return fmt.Sprint(L.CharSpacing) }, change: intRange(&L.CharSpacing, 0, 10)},
		{section: "Shape", label: "Alignment", value: func() string { return L.Align }, change: func(d int) {
			L.Align = cycle(config.Aligns, L.Align, d)
			m.save()
		}},
		{section: "Shape", label: "Shadow", value: func() string { return onOff(L.Shadow) }, change: toggle(&L.Shadow),
			help: "Fonts made of half blocks (▀▄) never get a shadow."},
		{section: "Shape", label: "Shadow X", value: func() string { return fmt.Sprint(L.ShadowX) }, change: intRange(&L.ShadowX, -5, 5)},
		{section: "Shape", label: "Shadow Y", value: func() string { return fmt.Sprint(L.ShadowY) }, change: intRange(&L.ShadowY, -5, 5)},
		{section: "Shape", label: "Shadow shade", value: func() string { return L.ShadowStyle }, change: func(d int) {
			L.ShadowStyle = cycle(config.ShadowStyles, L.ShadowStyle, d)
			m.save()
		}},

		{section: "Clock", label: "Time format", value: func() string {
			if c.Clock.Hour24 {
				return "24-hour"
			}
			return "12-hour"
		}, change: toggle(&c.Clock.Hour24), help: "12-hour shows AM/PM next to the clock."},
		{section: "Clock", label: "Leading zero", value: func() string {
			if c.Clock.Hour24 {
				return onOffEx(c.Clock.LeadingZero, "09:05", "9:05")
			}
			return onOffEx(c.Clock.LeadingZero, "01:05", "1:05")
		}, change: toggle(&c.Clock.LeadingZero), help: "Pad the first number with a zero (also on timers: 05:00)."},
		{section: "Clock", label: "Seconds", value: func() string { return onOff(c.Clock.Seconds) }, change: toggle(&c.Clock.Seconds)},
		{section: "Clock", label: "Day", value: func() string { return onOff(c.Clock.ShowDay) }, change: toggle(&c.Clock.ShowDay)},
		{section: "Clock", label: "Date", value: func() string { return onOff(c.Clock.ShowDate) }, change: toggle(&c.Clock.ShowDate)},
		{section: "Clock", label: "Date format", value: func() string { return m.env.Now().Format(c.Clock.DateFormat) }, change: func(d int) {
			var ls []string
			for _, f := range config.DateFormats {
				ls = append(ls, f.Layout)
			}
			c.Clock.DateFormat = cycle(ls, c.Clock.DateFormat, d)
			m.save()
		}},
		{section: "Clock", label: "Week number", value: func() string { return onOff(c.Clock.ShowWeek) }, change: toggle(&c.Clock.ShowWeek)},
		{section: "Clock", label: "Weather", value: func() string { return onOff(c.Clock.ShowWeather) }, change: toggle(&c.Clock.ShowWeather)},
		{section: "Clock", label: "Zen on start", value: func() string { return onOff(c.Clock.ZenOnStart) }, change: toggle(&c.Clock.ZenOnStart),
			help: "Start with only the clock showing (z toggles zen)."},

		{section: "Weather", label: "Location", value: func() string {
			if c.Weather.Auto {
				if city := weather.CityFromTimezone(weather.SystemTimezone()); city != "" {
					return "Auto (" + city + ")"
				}
				return "Auto (no city in timezone)"
			}
			if c.Weather.City == "" {
				return "Not set"
			}
			return c.Weather.City
		}, change: func(int) {
			// The hand-picked city is kept, so switching back restores it.
			c.Weather.Auto = !c.Weather.Auto
			m.save()
			m.pendingRefresh = true
		}, enter: m.searchCity, help: "←→ switches Auto / your city · Enter searches for a city."},
		{section: "Weather", label: "Refresh every", value: func() string { return mins(c.Weather.RefreshMinutes) }, change: func(d int) {
			c.Weather.RefreshMinutes = cycle(config.Refreshes, c.Weather.RefreshMinutes, d)
			m.save()
		}},

		{section: "Pomodoro", label: "Focus", value: func() string { return mins(c.Pomodoro.Focus) }, change: intRange(&c.Pomodoro.Focus, 1, 180)},
		{section: "Pomodoro", label: "Short break", value: func() string { return mins(c.Pomodoro.ShortBreak) }, change: intRange(&c.Pomodoro.ShortBreak, 1, 60)},
		{section: "Pomodoro", label: "Long break", value: func() string { return mins(c.Pomodoro.LongBreak) }, change: intRange(&c.Pomodoro.LongBreak, 1, 120)},
		{section: "Pomodoro", label: "Rounds before long", value: func() string { return fmt.Sprint(c.Pomodoro.Rounds) }, change: intRange(&c.Pomodoro.Rounds, 1, 12)},
		{section: "Pomodoro", label: "Auto-start breaks", value: func() string { return onOff(c.Pomodoro.AutoStartBreaks) }, change: toggle(&c.Pomodoro.AutoStartBreaks)},
		{section: "Pomodoro", label: "Auto-start focus", value: func() string { return onOff(c.Pomodoro.AutoStartFocus) }, change: toggle(&c.Pomodoro.AutoStartFocus)},

		{section: "Alerts", label: "Sound", value: func() string { return onOff(c.Alerts.Sound) }, change: toggle(&c.Alerts.Sound)},
		{section: "Alerts", label: "Test sound", value: func() string { return "↵" }, enter: func() tea.Cmd {
			m.env.Notifier.Test()
			m.env.Toast("♪ Playing the chime")
			return nil
		}},
		{section: "Alerts", label: "Notifications", value: func() string { return onOff(c.Alerts.Notifications) }, change: toggle(&c.Alerts.Notifications),
			help: "Desktop notifications when a timer or phase ends."},
	}
}

// sections lists the section names in order.
func (m *Model) sections() []string {
	var out []string
	for _, r := range m.rows {
		if len(out) == 0 || out[len(out)-1] != r.section {
			out = append(out, r.section)
		}
	}
	return out
}

// sectionRows returns the first row and the end (exclusive) of a section.
func (m *Model) sectionRows(name string) (int, int) {
	lo, hi := -1, -1
	for i, r := range m.rows {
		if r.section == name {
			if lo < 0 {
				lo = i
			}
			hi = i + 1
		}
	}
	return lo, hi
}

// NextSection jumps to the first setting of the next (d=1) or previous
// (d=-1) section.
func (m *Model) NextSection(d int) tea.Cmd {
	if m.picker != nil {
		m.picker.setGroup(m.picker.group + d) // gallery: Built-in ⇄ Custom
		return nil
	}
	secs := m.sections()
	cur := slices.Index(secs, m.rows[m.sel].section)
	next := secs[((cur+d)%len(secs)+len(secs))%len(secs)]
	m.sel, _ = m.sectionRows(next)
	return nil
}

// Random gives a random look.
func (m *Model) Random() tea.Cmd {
	if m.picker != nil {
		return nil // a pick list is open; its Cancel could not undo this
	}
	theme.Random(&m.env.Cfg.Look, m.rnd)
	m.save()
	m.env.Toast("Random style")
	return nil
}

// ForSave returns cfg as it should be written to disk: while the font gallery
// or theme popup previews options, the previously saved choice stays on disk.
func (m *Model) ForSave(cfg config.Config) config.Config {
	if m.previewFont != "" {
		cfg.Look.Font = m.previewFont
	}
	if m.previewLook != nil {
		cfg.Look.Theme = m.previewLook.Theme
		cfg.Look.Color = m.previewLook.Color
		cfg.Look.Gradient = m.previewLook.Gradient
		cfg.Look.GradientColor = m.previewLook.GradientColor
		cfg.Look.Accent = m.previewLook.Accent
	}
	return cfg
}

// TakeRefresh reports (once) that weather settings changed.
func (m *Model) TakeRefresh() bool {
	r := m.pendingRefresh
	m.pendingRefresh = false
	return r
}

// TakeFontPicked reports (once) that the user chose a font.
func (m *Model) TakeFontPicked() bool {
	p := m.fontPicked
	m.fontPicked = false
	return p
}

// --- theme popup menu -----------------------------------------------------

func (m *Model) openThemePicker() tea.Cmd {
	if m.picker != nil {
		return nil
	}
	origLook := m.env.Cfg.Look
	items := make([]string, len(theme.Themes))
	labels := make([]string, len(theme.Themes))
	sel := 0
	for i, th := range theme.Themes {
		items[i] = th.Name
		labels[i] = th.Label
		if th.Name == origLook.Theme {
			sel = i
		}
	}
	l := &list{
		title:   "Choose a theme",
		items:   items,
		labels:  labels,
		sel:     sel,
		popup:   true,
		current: origLook.Theme,
	}
	l.filter.Max = 30
	m.previewLook = &origLook
	l.onMove = func(name string) {
		theme.Apply(&m.env.Cfg.Look, name)
	}
	l.onPick = func(name string) {
		theme.Apply(&m.env.Cfg.Look, name)
		m.previewLook = nil
		m.save()
		m.picker = nil
		if name != origLook.Theme {
			m.env.Toast("Theme: " + theme.ByName(name).Label)
		}
	}
	l.onCancel = func() {
		m.env.Cfg.Look.Theme = origLook.Theme
		m.env.Cfg.Look.Color = origLook.Color
		m.env.Cfg.Look.Gradient = origLook.Gradient
		m.env.Cfg.Look.GradientColor = origLook.GradientColor
		m.env.Cfg.Look.Accent = origLook.Accent
		m.previewLook = nil
		m.picker = nil
	}
	l.render = func(c *ui.Ctx, idx int, selected bool, w int) string {
		th := theme.Themes[idx]
		mark := "  "
		nameSt := lipgloss.NewStyle().Foreground(c.UI.Text)
		if selected {
			mark = ui.Fg(c.UI.Accent).Bold(true).Render("▌ ")
			nameSt = nameSt.Bold(true)
		}
		suffix := ""
		if th.Name == l.current {
			suffix = " " + ui.Fg(c.UI.Accent).Bold(true).Render("✓")
		}
		swatch := themeSwatch(th)
		// Reserve space for mark (2) + swatch (3) + space (1) + suffix (2)
		maxName := max(4, w-8)
		name := ansi.Truncate(th.Label, maxName, "…")
		return mark + swatch + " " + nameSt.Render(name) + suffix
	}
	m.picker = l
	return nil
}

// PopupOpen reports whether a floating popup picker (such as the theme menu)
// is currently open.
func (m *Model) PopupOpen() bool { return m.picker != nil && m.picker.popup }

// PopupView renders the floating popup menu box (e.g. theme picker).
func (m *Model) PopupView(c *ui.Ctx, w, h int) ui.Block {
	l := m.picker
	if l == nil || !l.popup {
		return ui.Block{}
	}
	innerW := max(26, min(38, w-8))
	vis := l.visible()
	// Reserve rows for search (1), rule (1), spacer (1), buttons (1), border+pad (4)
	avail := max(3, min(len(theme.Themes), h-10))
	pos := l.pos(vis)
	if pos < l.scroll {
		l.scroll = pos
	}
	if pos >= l.scroll+avail {
		l.scroll = pos - avail + 1
	}
	l.scroll = max(0, min(l.scroll, max(0, len(vis)-avail)))

	var items []ui.Block
	for _, idx := range vis[l.scroll:min(len(vis), l.scroll+avail)] {
		idx := idx
		selected := idx == l.sel
		text := l.render(c, idx, selected, innerW)
		if pad := innerW - ui.Width(text); pad > 0 {
			text += strings.Repeat(" ", pad)
		}
		b := c.Link("pick-"+l.items[idx], text, lipgloss.NewStyle(), false, func() tea.Cmd {
			if l.sel == idx {
				l.onPick(l.items[idx])
				return nil
			}
			l.sel = idx
			l.onMove(l.items[idx])
			return nil
		})
		b.Zones[0].Inc = func() tea.Cmd { return m.Move(-1) }
		b.Zones[0].Dec = func() tea.Cmd { return m.Move(1) }
		items = append(items, b)
	}
	if len(vis) == 0 {
		items = append(items, c.Dim("  no matching theme"))
	}
	buttons := ui.HJoin(1,
		c.Button("pick-ok", "✓ Use theme", ui.Primary, m.Enter),
		c.Button("pick-cancel", "Cancel", ui.Plain, func() tea.Cmd { l.onCancel(); return nil }))

	parts := []ui.Block{searchField(c, l, innerW), c.Rule(innerW)}
	parts = append(parts, items...)
	if len(vis) > avail {
		parts = append(parts, c.Dim(fmt.Sprintf("  %d–%d of %d", l.scroll+1, min(len(vis), l.scroll+avail), len(vis))))
	}
	parts = append(parts, ui.Spacer(1), buttons)
	inner := ui.VJoin(ui.Start, parts...)
	title := lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true).Render(l.title)
	right := c.Dim(fmt.Sprintf("%d", len(vis))).String()
	bg := lipgloss.NewStyle()
	if c.UI.BG != nil {
		bg = bg.Background(c.UI.BG)
	}
	box := ui.TitledBox(inner, title, right, lipgloss.NewStyle().Foreground(c.UI.Accent), bg, 2, 1)
	// Base zone covers the popup so clicks inside don't trigger outside-dismiss,
	// while row and button zones added after it stay on top.
	box.Zones = append([]ui.Zone{{ID: "theme-popup", X: 0, Y: 0, W: box.W, H: box.H(), Click: func() tea.Cmd { return nil }}}, box.Zones...)
	return box
}

// --- font gallery ---------------------------------------------------------

func (m *Model) openFontPicker() tea.Cmd {
	if m.picker != nil {
		return nil
	}
	fonts := bigtext.ListFonts()
	orig := m.env.Cfg.Look.Font
	l := &list{title: "Fonts", items: fonts, labels: fonts, grid: true, current: orig, cols: 1,
		groups: []string{"Built-in", "Custom"}}
	l.filter.Max = 30
	for _, f := range fonts {
		g := 0
		if bigtext.IsCustom(f) {
			g = 1
		}
		l.groupOf = append(l.groupOf, g)
	}
	if i := slices.Index(fonts, orig); i >= 0 {
		l.sel = i
		l.group = l.groupOf[i]
	}
	m.previewFont = orig
	l.onMove = func(f string) { m.env.Cfg.Look.Font = f }
	l.onPick = func(f string) {
		m.env.Cfg.Look.Font = f
		m.previewFont = ""
		m.fontPicked = true
		m.save()
		m.picker = nil
		if f != orig {
			m.env.Toast("Font: " + f)
		}
	}
	l.onCancel = func() {
		m.env.Cfg.Look.Font = orig
		m.previewFont = ""
		m.picker = nil
	}
	m.picker = l
	return nil
}

// --- city search -----------------------------------------------------------

func (m *Model) searchCity() tea.Cmd {
	m.env.OpenInput("Search city", "Type a city name and press Enter (needs internet)", m.env.Cfg.Weather.City,
		func(q string) (string, tea.Cmd) {
			q = strings.TrimSpace(q)
			if q == "" {
				return "Type a city name", nil
			}
			client := m.env.Weather
			m.env.Toast("Searching for " + q + "…")
			return "", func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				ps, err := client.Search(ctx, q)
				return CitiesMsg{Query: q, Places: ps, Err: err}
			}
		})
	return nil
}

// Update handles messages for the panel (city results).
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	cm, ok := msg.(CitiesMsg)
	if !ok {
		return nil
	}
	if cm.Err != nil {
		m.env.OpenMessage("City search failed", cm.Err.Error())
		return nil
	}
	if len(cm.Places) == 0 {
		m.env.OpenMessage("No city found", "Nothing matched \""+cm.Query+"\". Try another spelling.")
		return nil
	}
	if m.picker != nil && (m.picker.grid || m.picker.popup) {
		// Replacing an open font or theme picker would leave its preview
		// behind, so the results wait until it is closed.
		m.waiting = &cm
		m.env.Toast("City results are ready · close this menu to see them")
		return nil
	}
	l := &list{title: "Pick a city"}
	for i, p := range cm.Places {
		l.items = append(l.items, fmt.Sprint(i))
		l.labels = append(l.labels, p.Label())
	}
	places := cm.Places
	l.onMove = func(string) {}
	l.onCancel = func() { m.picker = nil }
	l.onPick = func(item string) {
		var i int
		fmt.Sscan(item, &i)
		p := places[i]
		w := &m.env.Cfg.Weather
		w.Auto, w.City, w.Latitude, w.Longitude = false, p.Name, p.Lat, p.Lon
		m.save()
		m.picker = nil
		m.pendingRefresh = true
		m.env.Toast("Weather city: " + p.Label())
	}
	m.picker = l
	return nil
}

// ShowWaiting opens held-back city results once no picker is open.
func (m *Model) ShowWaiting() {
	if m.waiting != nil && m.picker == nil {
		cm := *m.waiting
		m.waiting = nil
		m.Update(cm)
	}
}

// DropWaiting forgets held-back city results (Customize is closing).
func (m *Model) DropWaiting() { m.waiting = nil }

// --- keys -----------------------------------------------------------------

// PickerOpen reports whether a pick list is showing.
func (m *Model) PickerOpen() bool { return m.picker != nil }

// TextKey sends typing to the open pick list's search. Returns true if used.
func (m *Model) TextKey(k tea.KeyPressMsg) bool {
	l := m.picker
	if l == nil {
		return false
	}
	switch k.String() {
	case "up", "down", "left", "right", "pgup", "pgdown", "home", "end", "enter", "esc", "tab", "shift+tab":
		return false
	}
	if l.filter.Key(k) {
		l.refilter()
		return true
	}
	return false
}

// Move moves the selection by d rows (a gallery row is several fonts).
func (m *Model) Move(d int) tea.Cmd {
	if l := m.picker; l != nil {
		if l.grid {
			l.step(d * max(1, l.cols))
		} else {
			l.step(d)
		}
		return nil
	}
	m.sel = max(0, min(len(m.rows)-1, m.sel+d))
	return nil
}

// Change changes the selected value (in the gallery: moves sideways).
func (m *Model) Change(d int) tea.Cmd {
	if l := m.picker; l != nil {
		if l.grid {
			l.step(d)
		}
		return nil
	}
	if r := m.rows[m.sel]; r.change != nil {
		r.change(d)
	}
	return nil
}

// Enter opens a picker, edits a field or runs an action.
func (m *Model) Enter() tea.Cmd {
	if l := m.picker; l != nil {
		vis := l.visible()
		if len(vis) == 0 {
			return nil
		}
		if !slices.Contains(vis, l.sel) {
			l.sel = vis[0]
		}
		l.onPick(l.items[l.sel])
		return nil
	}
	r := m.rows[m.sel]
	if r.enter != nil {
		return r.enter()
	}
	if r.change != nil {
		r.change(1)
	}
	return nil
}

// Search opens the font gallery.
func (m *Model) Search() tea.Cmd { return m.openFontPicker() }

// Escape clears the search, or closes a picker (restoring the font). It
// returns true if it did something; false means "close the panel".
func (m *Model) Escape() bool {
	if l := m.picker; l != nil {
		if l.filter.Value != "" {
			l.filter.Clear()
			l.refilter()
			return true
		}
		l.onCancel()
		return true
	}
	return false
}

// --- studio view ----------------------------------------------------------

// View draws the Customize Studio: split side-by-side at wide sizes (>= 96
// cols) or stacked preview-above-controls at standard/narrow sizes, with zero
// redundant box nesting. When the font gallery is open, it owns the canvas.
func (m *Model) View(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	if l := m.picker; l != nil && l.grid {
		return m.galleryView(c, w, h, now)
	}
	if w >= 96 && h >= 14 {
		// Side-by-side studio: controls left | vertical hairline | live preview right
		leftW := min(54, max(44, (w*46)/100))
		rightW := max(1, w-leftW-3) // 1 col gap + 1 col rule + 1 col gap
		padY := 0
		if h >= 18 {
			padY = 1
		}
		ctrl := m.controlsPane(c, leftW, max(4, h-padY*2))
		if padY > 0 {
			ctrl = ui.VJoin(ui.Start, ui.Spacer(padY), ctrl)
		}
		left := ui.Place(leftW, h, ui.Start, ui.Start, ctrl)
		div := vRule(c, h)
		right := ui.Place(rightW, h, ui.Center, ui.Center, m.previewPane(c, rightW, h, now))
		return ui.HJoin(1, left, div, right)
	}
	// Stacked studio for standard/narrow terminals: preview top, clean space,
	// section tabs (which carry their own underline rule) and settings below.
	ph := max(3, min(11, h-11))
	if h < 16 {
		ph = max(2, h-10)
	}
	prev := ui.Place(w, ph, ui.Center, ui.Center, m.Preview(c, w, ph, now, ui.LookOptions(m.env.Cfg.Look)))
	if m.env.Cfg.Look.Background != "" && m.env.Cfg.Look.Background != "none" {
		prev = ui.CompositeOver(m.bgPreview(c, w, ph), prev, 3)
	}
	ctrlH := max(4, h-ph-1)
	ctrlW := min(w, 66)
	controls := ui.Place(ctrlW, ctrlH, ui.Start, ui.Start, m.controlsPane(c, ctrlW, ctrlH))
	return ui.VJoin(ui.Center, prev, ui.Spacer(1), controls)
}

func vRule(c *ui.Ctx, h int) ui.Block {
	if h <= 0 {
		return ui.Empty(1, 0)
	}
	ch := lipgloss.NewStyle().Foreground(c.UI.Faint).Render("│")
	lines := make([]string, h)
	for i := range lines {
		lines[i] = ch
	}
	return ui.Block{Lines: lines, W: 1}
}

func (m *Model) controlsPane(c *ui.Ctx, w, h int) ui.Block {
	if m.picker != nil && !m.picker.popup {
		return m.listView(c, w, h)
	}
	tabs := m.sectionTabs(c, w)
	bodyH := max(1, h-tabs.H()-1)
	body := m.rowsView(c, w, bodyH)
	return ui.VJoin(ui.Start, tabs, ui.Spacer(1), body)
}

// sectionTabs renders the horizontal section bar ("Style  Shape  Clock  ...")
// with a subtle underline rule beneath the active section.
func (m *Model) sectionTabs(c *ui.Ctx, w int) ui.Block {
	cur := m.rows[m.sel].section
	secs := m.sections()
	short := map[string]string{
		"Style": "Style", "Shape": "Shape", "Clock": "Clock",
		"Weather": "Wthr", "Pomodoro": "Pomo", "Alerts": "Alrt",
	}
	// Decide whether full section names fit within w.
	fullW := 0
	for i, s := range secs {
		if i > 0 {
			fullW += 2
		}
		fullW += ui.Width(s)
	}
	useShort := fullW > w

	var blocks []ui.Block
	var rule strings.Builder
	faint := lipgloss.NewStyle().Foreground(c.UI.Faint)
	acc := lipgloss.NewStyle().Foreground(c.UI.Accent)
	used := 0
	for i, s := range secs {
		s := s
		label := s
		if useShort {
			label = short[s]
		}
		gap := 0
		if i > 0 {
			gap = 2
			if useShort {
				gap = 1
			}
		}
		lw := ui.Width(label)
		if used+gap+lw > w && i > 0 {
			break
		}
		if gap > 0 {
			blocks = append(blocks, ui.Text(strings.Repeat(" ", gap)))
			rule.WriteString(faint.Render(strings.Repeat("─", gap)))
			used += gap
		}
		id := "sec-" + s
		st := lipgloss.NewStyle().Foreground(c.UI.Dim)
		active := s == cur
		if active {
			st = lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true)
		} else if id == c.Hover {
			st = st.Foreground(c.UI.Accent)
		}
		b := ui.Text(st.Render(label)).WithZone(ui.Zone{ID: id, Click: func() tea.Cmd {
			if m.picker == nil {
				m.sel, _ = m.sectionRows(s)
			}
			return nil
		}})
		blocks = append(blocks, b)
		if active {
			rule.WriteString(acc.Render(strings.Repeat("━", b.W)))
		} else {
			rule.WriteString(faint.Render(strings.Repeat("─", b.W)))
		}
		used += b.W
	}
	if rem := w - used; rem > 0 {
		rule.WriteString(faint.Render(strings.Repeat("─", rem)))
	}
	top := ui.Place(w, 1, ui.Start, ui.Start, ui.HJoin(0, blocks...))
	return ui.VJoin(ui.Start, top, ui.Text(rule.String()))
}

func (m *Model) rowsView(c *ui.Ctx, w, h int) ui.Block {
	r := m.rows[m.sel]
	lo, hi := m.sectionRows(r.section)
	help := r.help
	var foot []ui.Block
	if help != "" && h >= 5 {
		foot = append(foot, c.Rule(w))
		for _, l := range strings.Split(wrap(help, max(8, w-2)), "\n") {
			foot = append(foot, c.Dim(" "+l))
		}
	}
	avail := max(1, h-len(foot))
	n := hi - lo
	pos := m.sel - lo
	if pos < m.scroll {
		m.scroll = pos
	}
	if pos >= m.scroll+avail {
		m.scroll = pos - avail + 1
	}
	m.scroll = max(0, min(m.scroll, max(0, n-avail)))

	var rows []ui.Block
	for i := lo + m.scroll; i < min(hi, lo+m.scroll+avail); i++ {
		rows = append(rows, m.rowView(c, i, w))
	}
	// Pin the contextual help cleanly at the bottom of the pane.
	listBlock := ui.Place(w, avail, ui.Start, ui.Start, ui.VJoin(ui.Start, rows...))
	parts := append([]ui.Block{listBlock}, foot...)
	return ui.VJoin(ui.Start, parts...)
}

// valueStyle colours On/Off values so they read at a glance.
func valueStyle(c *ui.Ctx, val string, strong bool) string {
	st := lipgloss.NewStyle().Foreground(c.UI.Text)
	switch {
	case strings.HasPrefix(val, "● On"):
		st = st.Foreground(c.UI.Accent)
	case strings.HasPrefix(val, "○ Off"):
		st = st.Foreground(c.UI.Dim)
	}
	if strong {
		st = st.Bold(true)
	}
	return st.Render(val)
}

func (m *Model) rowView(c *ui.Ctx, i, w int) ui.Block {
	r := m.rows[i]
	selected := i == m.sel
	id := fmt.Sprintf("row-%d", i)
	labelSt := lipgloss.NewStyle().Foreground(c.UI.Text)
	mark := "  "
	if selected {
		labelSt = labelSt.Bold(true)
		mark = ui.Fg(c.UI.Accent).Bold(true).Render("▌ ")
	} else if id == c.Hover {
		labelSt = labelSt.Foreground(c.UI.Accent)
	}
	labelColW := min(20, max(12, w/2-2))
	labTxt := ansi.Truncate(r.label, labelColW, "…")
	label := ui.Text(mark + labelSt.Render(fmt.Sprintf("%-*s", labelColW, labTxt)))

	val := r.value()
	valW := max(4, w-label.W-5)
	if ui.Width(val) > valW {
		val = ansi.Truncate(val, valW, "…") // keeps colour codes whole
	}
	styled := valueStyle(c, val, selected)
	arrowSt := lipgloss.NewStyle().Foreground(c.UI.Faint)
	if selected {
		arrowSt = lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true)
	}
	var right ui.Block
	switch {
	case r.opens:
		right = c.Link(id+"-go", styled+arrowSt.Render(" ›"), lipgloss.NewStyle(), false, func() tea.Cmd { m.sel = i; return r.enter() })
	case r.change != nil && selected:
		dec := c.Link(id+"-dec", "‹ ", arrowSt, false, func() tea.Cmd { m.sel = i; r.change(-1); return nil })
		inc := c.Link(id+"-inc", " ›", arrowSt, false, func() tea.Cmd { m.sel = i; r.change(1); return nil })
		right = ui.HJoin(0, dec, ui.Text(styled), inc)
	case r.change != nil:
		right = ui.Text(styled + "  ")
	default:
		right = c.Link(id+"-go", styled+"  ", lipgloss.NewStyle(), false, func() tea.Cmd { m.sel = i; return r.enter() })
	}
	gap := max(1, w-label.W-right.W)
	rowB := ui.HJoin(0, label, ui.Empty(gap, 1), right)
	click := func() tea.Cmd { m.sel = i; return nil }
	switch {
	case r.opens || (r.change == nil && r.enter != nil):
		click = func() tea.Cmd { m.sel = i; return r.enter() }
	case r.enter != nil && selected:
		click = r.enter
	case r.change != nil && selected:
		click = func() tea.Cmd { r.change(1); return nil }
	}
	z := ui.Zone{ID: id, X: 0, Y: 0, W: rowB.W, H: 1, Click: click}
	if r.change != nil && !r.opens {
		z.Inc = func() tea.Cmd { m.sel = i; r.change(1); return nil }
		z.Dec = func() tea.Cmd { m.sel = i; r.change(-1); return nil }
	} else {
		z.Inc = func() tea.Cmd { return m.Move(-1) }
		z.Dec = func() tea.Cmd { return m.Move(1) }
	}
	// row zone first so the arrow zones (added later, on top) win
	rowB.Zones = append([]ui.Zone{z}, rowB.Zones...)
	return rowB
}

func (m *Model) bgPreview(c *ui.Ctx, w, h int) ui.Block {
	col := m.env.Cfg.Look.BackgroundColor
	custom := col != ""
	if !custom {
		col = m.env.Cfg.Look.Color
	}
	return ui.Block{
		Lines: background.Render(w, h, background.Options{
			Name:        m.env.Cfg.Look.Background,
			Color:       col,
			CustomColor: custom,
			ThemeBG:     c.UI.T.BG,
			DarkBG:      c.UI.DarkBG,
		}),
		W: w,
	}
}

func (m *Model) previewPane(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	o := ui.LookOptions(m.env.Cfg.Look)
	badge := ui.Place(w, 1, ui.Center, ui.Start, c.Faint("PREVIEW"))
	author, lic := bigtext.FontInfo(m.env.Cfg.Look.Font)
	meta := m.env.Cfg.Look.Font
	if author != "" {
		meta += " · by " + author
	}
	if lic != "" {
		meta += " · " + lic
	}
	info := c.Dim(ansi.Truncate(meta, max(1, w), "…"))
	clock := m.Preview(c, w, max(1, h-4), now, o)
	fg := ui.Place(w, h, ui.Center, ui.Center, ui.VJoin(ui.Center, badge, ui.Spacer(1), clock, ui.Spacer(1), info))
	if m.env.Cfg.Look.Background != "" && m.env.Cfg.Look.Background != "none" {
		return ui.CompositeOver(m.bgPreview(c, w, h), fg, 3)
	}
	return fg
}

// searchField is "⌕ text▏" or a dim placeholder.
func searchField(c *ui.Ctx, l *list, w int) ui.Block {
	if l.filter.Value == "" {
		txt := ui.Fg(c.UI.Dim).Render("⌕ type to search") + ui.Fg(c.UI.Accent).Render("▏")
		return ui.Text(ansi.Truncate(txt, max(1, w), ""))
	}
	v := []rune(l.filter.Value)
	maxRunes := max(1, w-4)
	if len(v) > maxRunes {
		v = v[len(v)-maxRunes:]
	}
	return ui.Text(ui.Fg(c.UI.Accent).Bold(true).Render("⌕ ") + ui.Fg(c.UI.Text).Bold(true).Render(string(v)) + ui.Fg(c.UI.Accent).Render("▏"))
}

// listView is the city results list.
func (m *Model) listView(c *ui.Ctx, w, h int) ui.Block {
	l := m.picker
	head := []ui.Block{
		ui.Text(ui.Fg(c.UI.Text).Bold(true).Render(l.title)),
		searchField(c, l, w),
		c.Rule(w),
	}
	vis := l.visible()
	avail := max(1, h-len(head)-2)
	pos := l.pos(vis)
	if pos < l.scroll {
		l.scroll = pos
	}
	if pos >= l.scroll+avail {
		l.scroll = pos - avail + 1
	}
	l.scroll = max(0, min(l.scroll, max(0, len(vis)-avail)))
	var items []ui.Block
	for _, idx := range vis[l.scroll:min(len(vis), l.scroll+avail)] {
		idx := idx
		st := lipgloss.NewStyle().Foreground(c.UI.Text)
		mark := "  "
		if idx == l.sel {
			st = st.Bold(true)
			mark = ui.Fg(c.UI.Accent).Bold(true).Render("▌ ")
		}
		text := mark + st.Render(ansi.Truncate(l.labels[idx], max(1, w-3), "…"))
		b := c.Link("pick-"+l.items[idx], text, lipgloss.NewStyle(), false, func() tea.Cmd {
			if l.sel == idx {
				l.onPick(l.items[idx])
				return nil
			}
			l.sel = idx
			l.onMove(l.items[idx])
			return nil
		})
		b.Zones[0].Inc = func() tea.Cmd { return m.Move(-1) }
		b.Zones[0].Dec = func() tea.Cmd { return m.Move(1) }
		items = append(items, b)
	}
	if len(vis) == 0 {
		items = append(items, c.Dim("  nothing matches"))
	}
	buttons := ui.HJoin(1,
		c.Button("pick-ok", "✓ Use", ui.Primary, m.Enter),
		c.Button("pick-cancel", "Cancel", ui.Plain, func() tea.Cmd { l.onCancel(); return nil }))
	parts := append(head, items...)
	parts = append(parts, ui.Spacer(1), buttons)
	return ui.VJoin(ui.Start, parts...)
}

// sampleText is what each gallery tile shows.
const sampleText = "12:34"

// fitSample draws the sample for a tile. A font too wide for it gets tighter
// spacing, then fewer digits; plain text (which says nothing about the font)
// is the last resort.
func fitSample(o bigtext.Options, w, h int) bigtext.Result {
	r := bigtext.Fit(sampleText, o, w, h)
	for _, text := range []string{sampleText, "123", "12", "1"} {
		for _, sp := range []int{o.Spacing, 1, 0} {
			if !r.Plain {
				return r
			}
			oo := o
			oo.Spacing = min(sp, o.Spacing)
			r = bigtext.Fit(text, oo, w, h)
		}
	}
	if r.Plain {
		return bigtext.Fit(sampleText, o, w, h)
	}
	return r
}

// galleryView shows every font as a specimen tile with a live sample, in rows.
func (m *Model) galleryView(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	l := m.picker
	vis := l.visible()
	title := ui.Text(ui.Fg(c.UI.Text).Bold(true).Render("Choose a font"))
	var tabs []ui.Block
	for g, gn := range l.groups {
		g := g
		id := "fgroup-" + gn
		st := lipgloss.NewStyle().Foreground(c.UI.Dim)
		switch {
		case g == l.group:
			st = lipgloss.NewStyle().Foreground(c.UI.OnAcc).Background(c.UI.Accent).Bold(true)
		case id == c.Hover:
			st = st.Foreground(c.UI.Accent)
		}
		b := ui.Text(st.Render(fmt.Sprintf(" %s %d ", gn, l.groupCount(g))))
		tabs = append(tabs, b.WithZone(ui.Zone{ID: id, Click: func() tea.Cmd { l.setGroup(g); return nil }}))
	}
	if len(tabs) > 0 && w >= 72 {
		tabs = append(tabs, c.Dim(" Tab"))
	}
	left := ui.HJoin(2, title, ui.HJoin(1, tabs...))
	searchW := min(28, max(12, w-left.W-2))
	search := searchField(c, l, searchW)
	var head ui.Block
	if left.W+2+search.W <= w {
		head = ui.HJoin(0, left, ui.Empty(w-left.W-search.W, 1), search)
	} else {
		head = ui.Place(w, 1, ui.Start, ui.Start, left)
	}

	// footer: the selected font's credits and the buttons
	name := ""
	if len(vis) > 0 && slices.Contains(vis, l.sel) {
		name = l.items[l.sel]
	}
	buttons := ui.HJoin(1,
		c.Button("pick-ok", "✓ Use font", ui.Primary, m.Enter),
		c.Button("pick-cancel", "Cancel", ui.Plain, func() tea.Cmd { l.onCancel(); return nil }))
	credit := ""
	if name != "" {
		author, lic := bigtext.FontInfo(name)
		credit = ui.Fg(c.UI.Text).Bold(true).Render(name)
		if author != "" || lic != "" {
			credit += ui.Fg(c.UI.Dim).Render(" · by " + author + " · " + lic)
		}
		credit = ansi.Truncate(credit, max(1, w-buttons.W-2), "…")
	}
	foot := ui.HJoin(0, ui.Text(credit), ui.Empty(max(1, w-ui.Width(credit)-buttons.W), 1), buttons)

	// tile size: as many columns as fit (tiles at least 36 wide,
	// so most fonts can show the whole sample)
	const gap = 1
	cols := max(1, min(5, (w+gap)/(36+gap)))
	tileW := (w - gap*(cols-1)) / cols
	fixed := head.H() + foot.H() + 2 // + spacer and scroll line
	// 8 lines are enough for every font. Keep two rows of tiles (with room for
	// the preview above when tiles are tall); short windows get one tall row,
	// as in tiles under 5 lines half of the fonts would not fit.
	sampleH := max(4, min(8, h-fixed-2))
	for _, sh := range []int{8, 7, 6, 5} {
		if h-fixed-7 >= 2*(sh+2) || (sh == 5 && h-fixed >= 2*(sh+2)) {
			sampleH = sh
			break
		}
	}

	// Full-size live preview of the highlighted font on top when height allows
	var preview ui.Block
	if ph := min(11, h-fixed-2*(sampleH+2)-1); ph >= 6 {
		preview = ui.VJoin(ui.Start,
			ui.Place(w, ph, ui.Center, ui.Center, m.Preview(c, w, ph, now, ui.LookOptions(m.env.Cfg.Look))),
			c.Rule(w))
	}
	avail := max(3, h-fixed-preview.H())
	tileH := sampleH + 2
	rows := max(1, avail/tileH)
	l.cols = cols

	pos := l.pos(vis)
	selRow := pos / cols
	if selRow < l.scroll {
		l.scroll = selRow
	}
	if selRow >= l.scroll+rows {
		l.scroll = selRow - rows + 1
	}
	totalRows := (len(vis) + cols - 1) / cols
	l.scroll = max(0, min(l.scroll, max(0, totalRows-rows)))

	o := ui.LookOptions(m.env.Cfg.Look)
	o.Scale = min(o.Scale, 1)
	var gridRows []ui.Block
	for r := l.scroll; r < min(totalRows, l.scroll+rows); r++ {
		var tiles []ui.Block
		for k := 0; k < cols; k++ {
			p := r*cols + k
			if p >= len(vis) {
				tiles = append(tiles, ui.Empty(tileW, tileH))
				continue
			}
			tiles = append(tiles, m.tile(c, l, vis[p], tileW, tileH, o))
		}
		gridRows = append(gridRows, ui.HJoin(gap, tiles...))
	}
	var grid ui.Block
	switch {
	case len(vis) == 0 && l.filter.Value == "" && l.groups != nil && l.group == 1:
		grid = ui.Place(w, avail, ui.Center, ui.Center, ui.VJoin(ui.Center,
			c.Dim("No custom fonts yet."),
			c.Dim("Put .ttf or .otf files in "+bigtext.CustomDir()+" and restart Tickr."),
			c.Dim("Pixel fonts look best.")))
	case len(vis) == 0:
		grid = ui.Place(w, avail, ui.Center, ui.Center, c.Dim("No font matches “"+l.filter.Value+"” here · Tab: other group · Esc clears the search"))
	default:
		grid = ui.Place(w, avail, ui.Center, ui.Start, ui.VJoin(ui.Start, gridRows...))
	}
	more := ""
	if totalRows > rows {
		more = fmt.Sprintf("rows %d–%d of %d", l.scroll+1, min(totalRows, l.scroll+rows), totalRows)
	}
	scrollHint := ui.Place(w, 1, ui.End, ui.Start, c.Dim(more))
	return ui.VJoin(ui.Start, preview, head, ui.Spacer(1), grid, scrollHint, foot)
}

// tile draws one font sample in a rounded frame with the name in the top
// edge; the selected tile gets the accent colour.
func (m *Model) tile(c *ui.Ctx, l *list, idx, w, h int, o bigtext.Options) ui.Block {
	name := l.items[idx]
	selected := idx == l.sel
	id := "font-" + name
	border := lipgloss.NewStyle().Foreground(c.UI.Faint)
	nameSt := lipgloss.NewStyle().Foreground(c.UI.Dim)
	switch {
	case selected:
		border = lipgloss.NewStyle().Foreground(c.UI.Accent)
		nameSt = lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true)
	case id == c.Hover:
		border = lipgloss.NewStyle().Foreground(c.UI.Dim)
		nameSt = lipgloss.NewStyle().Foreground(c.UI.Text)
	}
	label := name
	if name == l.current {
		label += " ✓"
	}
	label = ansi.Truncate(label, max(1, w-6), "…")
	top := border.Render("╭─ ") + nameSt.Render(label) + border.Render(" "+strings.Repeat("─", max(0, w-5-ui.Width(label)))+"╮")
	o.Font = name
	sample := ui.Big(fitSample(o, max(1, w-4), max(1, h-2)))
	inner := ui.Place(max(1, w-2), max(1, h-2), ui.Center, ui.Center, sample)
	lines := []string{top}
	for _, ln := range inner.Lines {
		lines = append(lines, border.Render("│")+ln+border.Render("│"))
	}
	lines = append(lines, border.Render("╰"+strings.Repeat("─", max(0, w-2))+"╯"))
	b := ui.Block{Lines: lines, W: w}
	return b.WithZone(ui.Zone{ID: id, Click: func() tea.Cmd {
		if l.sel == idx {
			l.onPick(name)
			return nil
		}
		l.sel = idx
		l.onMove(name)
		return nil
	}, Inc: func() tea.Cmd { return m.Move(-1) }, Dec: func() tea.Cmd { return m.Move(1) }})
}

// wrap breaks text into lines of at most w columns at spaces.
func wrap(s string, w int) string {
	if w <= 0 || ui.Width(s) <= w {
		return s
	}
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && ui.Width(line)+1+ui.Width(word) > w {
			out = append(out, line)
			line = word
			continue
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
