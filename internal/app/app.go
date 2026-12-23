// Package app is the root Bubble Tea model: tabs, zen mode, help, dialogs,
// ticking, mouse and keyboard routing.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tickr/internal/background"
	"tickr/internal/bigtext"
	"tickr/internal/clock"
	"tickr/internal/config"
	"tickr/internal/countdown"
	"tickr/internal/customize"
	"tickr/internal/notify"
	"tickr/internal/pomodoro"
	"tickr/internal/power"
	"tickr/internal/systimer"
	"tickr/internal/theme"
	"tickr/internal/timer"
	"tickr/internal/ui"
	"tickr/internal/weather"
)

// Tab is one of the four screens.
type Tab int

const (
	TabClock Tab = iota
	TabSystem
	TabPomodoro
	TabTimer
)

var tabNames = []string{"Clock", "System", "Pomodoro", "Timer"}
var tabShort = []string{"Clk", "Sys", "Pom", "Tmr"}

// TabByName maps "clock", "timer", "pomodoro", "system".
func TabByName(s string) (Tab, bool) {
	for i, n := range tabNames {
		if strings.EqualFold(n, s) {
			return Tab(i), true
		}
	}
	return 0, false
}

// Options from the command line.
type Options struct {
	Version   string
	Zen       bool
	Tab       Tab
	TabSet    bool
	Timer     time.Duration
	FakePower bool
	// Now can be replaced in tests.
	Now func() time.Time
}

type tickMsg struct {
	seq int
	at  time.Time
}

// bellMsg asks for a terminal bell (sent from the sound goroutine).
type bellMsg struct{}

// saveMsg writes the settings after a short pause (see saveConfig).
type saveMsg struct{ seq int }

// saveDelay groups quick changes (wheel scrolling in Customize) into one write.
const saveDelay = 400 * time.Millisecond

// tick speeds
const (
	tickMinute = iota
	tickSecond
	tickFast
)

// Minimum usable terminal dimensions.
const (
	minW = 40
	minH = 10
)

// shellLayout holds responsive geometry decisions derived in one place.
type shellLayout struct {
	tooSmall   bool
	showBrand  bool
	shortTabs  bool
	tabNumbers bool
	footerRule bool
	twoColHelp bool
}

func computeLayout(w, h int) shellLayout {
	return shellLayout{
		tooSmall:   w < minW || h < minH,
		showBrand:  w >= 72,
		shortTabs:  w < 58,
		tabNumbers: w >= 100,
		footerRule: h >= 18,
		// Use a 2-column cheat sheet on wide terminals where a single column
		// would otherwise require scrolling.
		twoColHelp: w >= 96 && h >= 20 && h < 52,
	}
}

// Model is the root model.
type Model struct {
	opts      Options
	cfg       config.Config
	state     config.State
	baseCfg   config.Config // settings as last loaded or saved by this window
	baseState config.State  // state as last loaded or saved by this window
	cfgPath   string
	statePath string
	env       *ui.Env
	notifier  *notify.Notifier
	runner    *power.Runner
	wclient   *weather.Client
	ws        weatherState

	clock *clock.Model
	timer *timer.Model
	pomo  *pomodoro.Model
	sys   *systimer.Model
	cust  *customize.Model

	tab         Tab
	zen         bool
	help        bool
	helpScroll  int
	customizing bool
	dialog      *Dialog

	toastText  string
	toastUntil time.Time
	lastBG     string // remembers the previous background when toggling off with b

	w, h   int
	darkBG bool // terminal background hint for "system" theme (default true)
	zones  []ui.Zone
	hover  string
	focus  string

	lastClick              time.Time
	lastClickX, lastClickY int

	send      func(tea.Msg) // set by Attach; used by background goroutines
	saveDue   bool          // settings changed and not written yet
	saveSeq   int           // last scheduled save
	savedSeq  int           // last save that ran
	tzCity    string        // city from the system timezone (cached)
	tzChecked time.Time

	tickSeq  int
	tickMode int
	lastTick time.Time

	dirty   bool
	view    tea.View
	hasView bool
}

// New builds the app. Problems loading the config are shown as a toast.
func New(o Options) *Model {
	if o.Now == nil {
		o.Now = time.Now
	}
	m := &Model{opts: o, cfgPath: config.Path(), statePath: config.StatePath(), darkBG: true, dirty: true}
	var loadErr error
	m.cfg, loadErr = config.Load(m.cfgPath)
	m.state = config.LoadState(m.statePath)
	m.baseState = m.state
	m.notifier = &notify.Notifier{Bell: func() {
		if m.send != nil {
			m.send(bellMsg{})
		}
	}}
	m.notifier.OnMissing = func(s string) { m.toast(s) }
	m.runner = &power.Runner{Fake: o.FakePower, Log: func(s string) {
		m.toast(s)
		logFake(s)
	}}
	m.wclient = weather.New(o.Version)
	m.env = &ui.Env{
		Cfg: &m.cfg, State: &m.state, Notifier: m.notifier, Weather: m.wclient,
		Now: m.now, Toast: m.toast, SaveConfig: m.saveConfig, SaveState: m.saveState,
		OpenInput: m.openInput, OpenConfirm: m.openConfirm, OpenMessage: m.openMessage,
	}
	m.clock = clock.New(m.env)
	m.clock.WeatherLine = m.weatherLine
	m.timer = timer.New(m.env)
	m.pomo = pomodoro.New(m.env)
	actions := power.Available()
	m.sys = systimer.New(m.env, m.runner, actions)
	m.cust = customize.New(m.env, func(c *ui.Ctx, w, h int, now time.Time, opt bigtext.Options) ui.Block {
		return m.clock.Render(c, w, h, now, opt)
	})
	if !bigtext.Has(m.cfg.Look.Font) {
		bad := m.cfg.Look.Font
		m.cfg.Look.Font = config.DefaultFont
		m.toast("Font " + bad + " not found; using " + config.DefaultFont)
	}
	// Taken after the font check: a missing font is only replaced on screen,
	// the saved choice comes back when the font does.
	m.baseCfg = m.cfg
	m.zen = o.Zen || m.cfg.Clock.ZenOnStart
	if o.TabSet {
		m.tab = o.Tab
	}
	if o.Timer > 0 {
		m.tab = TabTimer
		m.timer.StartWith(o.Timer)
	}
	if loadErr != nil {
		m.toast("Settings problem: " + loadErr.Error())
	}
	m.syncNotifier()
	return m
}

func logFake(s string) {
	dir := config.StateDir()
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "fake-power.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), s)
}

func (m *Model) now() time.Time { return m.opts.Now() }

func (m *Model) toast(s string) {
	m.toastText = s
	m.toastUntil = m.now().Add(2500 * time.Millisecond)
	m.dirty = true
}

// Attach lets background work (the sound player) send messages to the app.
func (m *Model) Attach(p *tea.Program) { m.send = p.Send }

// saveConfig marks the settings as changed; they are written shortly after
// (quick changes are grouped) and always on exit (Flush).
func (m *Model) saveConfig() {
	m.saveDue = true
	m.syncNotifier()
}

func (m *Model) savePending() bool { return m.saveSeq != m.savedSeq }

// Flush writes changed settings now. main calls it after the app exits.
func (m *Model) Flush() error {
	if !m.saveDue {
		return nil
	}
	m.saveDue = false
	cfg := m.cfg
	if m.cust != nil {
		cfg = m.cust.ForSave(cfg)
	}
	base := m.baseCfg
	if m.cust != nil && m.cust.TakeFontPicked() {
		base.Look.Font = "" // picked by hand: save it even if it looks unchanged
	}
	if err := config.SaveMerged(m.cfgPath, base, cfg); err != nil {
		m.toast("Could not save settings: " + err.Error())
		return err
	}
	m.baseCfg = cfg
	return nil
}

// saveState adds this window's changes to the state file (see MergeState).
func (m *Model) saveState() {
	merged := config.MergeState(m.baseState, m.state, config.LoadState(m.statePath))
	if err := config.SaveState(m.statePath, merged); err != nil {
		m.toast("Could not save state: " + err.Error())
		return
	}
	m.state.PomodoroToday = merged.PomodoroToday
	m.baseState = m.state
}

func (m *Model) syncNotifier() {
	m.notifier.Sound = m.cfg.Alerts.Sound
	m.notifier.Notifications = m.cfg.Alerts.Notifications
}

// busy reports something that quitting would stop.
func (m *Model) busy() string {
	switch {
	case m.sys.Armed:
		return fmt.Sprintf("A %s is scheduled; quitting cancels it.", strings.ToLower(m.sys.Action.String()))
	case m.timer.Running():
		return "The timer is running; quitting stops it."
	case m.pomo.Running():
		return "A pomodoro is running; quitting stops it."
	}
	return ""
}

func (m *Model) quit() tea.Cmd {
	if why := m.busy(); why != "" {
		if m.dialog != nil && m.dialog.Title == "Quit Tickr?" {
			return nil
		}
		m.openConfirm("Quit Tickr?", why+"\nQuit anyway?", "Quit", func() tea.Cmd {
			m.sys.Armed = false
			return tea.Quit
		})
		m.dialog.Hint = "Ctrl+C again quits"
		return nil
	}
	return tea.Quit
}

func (m *Model) setTab(t Tab) {
	m.tab = t
	m.focus = ""
	m.setCustomize(false)
}

func (m *Model) setCustomize(on bool) {
	if !on && m.customizing {
		m.cust.DropWaiting()
		for m.cust.Escape() {
		}
	}
	m.customizing = on
	if on {
		m.zen = false
	}
	m.focus = ""
}

func (m *Model) toggleBackground() tea.Cmd {
	if m.hasBackground() {
		m.lastBG = m.cfg.Look.Background
		m.cfg.Look.Background = "none"
		m.toast("Background hidden")
	} else {
		restore := m.lastBG
		if restore == "" || restore == "none" {
			restore = config.Default().Look.Background
		}
		m.cfg.Look.Background = restore
		m.toast("Background: " + background.LabelOf(restore))
	}
	m.saveConfig()
	return nil
}

func (m *Model) escape() tea.Cmd {
	switch {
	case m.help:
		m.help = false
	case m.zen:
		m.zen = false
		m.focus = ""
	case m.focus != "":
		m.focus = ""
	}
	return nil
}

func (m *Model) pressFocused() tea.Cmd {
	if z := zoneByID(m.zones, m.focus); z != nil && z.Click != nil {
		return z.Click()
	}
	return nil
}

// --- ticking ------------------------------------------------------------------

func (m *Model) wantTick() int {
	now := m.now()
	if m.timer.Flashing(now) {
		return tickFast
	}
	// The System tab's preview counts down even when not armed; idle Timer
	// and Pomodoro screens do not change, so they can tick slowly.
	if m.timer.Running() || m.pomo.Running() || m.sys.Armed || now.Before(m.toastUntil) ||
		m.tab == TabSystem || m.customizing ||
		(m.cfg.Clock.Seconds && m.tab == TabClock) {
		return tickSecond
	}
	return tickMinute
}

func (m *Model) scheduleTick() tea.Cmd {
	m.tickSeq++
	m.tickMode = m.wantTick()
	seq := m.tickSeq
	now := time.Now()
	var d time.Duration
	switch m.tickMode {
	case tickFast:
		d = 200 * time.Millisecond
	case tickSecond:
		d = time.Until(now.Truncate(time.Second).Add(time.Second)) + 5*time.Millisecond
	default:
		// At most 10 s: Go timers stop while the computer is suspended, so a
		// long wait would leave the clock showing the old time after a resume.
		d = min(10*time.Second, time.Until(now.Truncate(time.Minute).Add(time.Minute))+5*time.Millisecond)
	}
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg{seq: seq, at: t} })
}

func (m *Model) onTick(now time.Time) tea.Cmd {
	var cmds []tea.Cmd
	// Woke up from suspend (or the clock jumped): refresh the weather and
	// repaint cleanly. Wall clock on purpose (Round(0)): the monotonic clock
	// stops during suspend.
	wall := now.Round(0)
	var gap time.Duration
	if !m.lastTick.IsZero() {
		gap = wall.Sub(m.lastTick)
	}
	if gap > 3*time.Minute {
		m.ws.next = time.Time{}
	}
	m.lastTick = wall
	m.timer.Tick(now)
	m.pomo.Tick(now)
	if cmd := m.sys.Tick(now); cmd != nil {
		cmds = append(cmds, cmd)
	}
	// The last-minute warning must be seen: close anything on top of it.
	if m.sys.Warning(now) && (m.dialog != nil || m.help) {
		m.dialog, m.help = nil, false
	}
	// Longest normal tick is 10 s; a bigger jump means a resume from suspend.
	if gap > 15*time.Second {
		cmds = append(cmds, tea.ClearScreen, tea.RequestWindowSize)
	}
	cmds = append(cmds, m.weatherCmd(false), m.scheduleTick())
	m.dirty = true
	return tea.Batch(cmds...)
}

// --- Bubble Tea -------------------------------------------------------------------

// Init starts the clock, queries terminal background for System theme, and
// kicks off the initial weather fetch.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.scheduleTick(), m.weatherCmd(true), tea.RequestBackgroundColor)
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.cust.ShowWaiting()
	// customize may have changed weather settings
	if m.cust.TakeRefresh() {
		m.resetWeather()
		cmd = tea.Batch(cmd, m.weatherCmd(true))
	}
	if m.saveDue && !m.savePending() {
		m.saveSeq++
		seq := m.saveSeq
		cmd = tea.Batch(cmd, tea.Tick(saveDelay, func(time.Time) tea.Msg { return saveMsg{seq} }))
	}
	// switch tick speed right away when needed (e.g. a timer was started)
	if _, isTick := msg.(tickMsg); !isTick && m.wantTick() > m.tickMode {
		cmd = tea.Batch(cmd, m.scheduleTick())
	}
	return m, cmd
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.dirty = true
	case tea.BackgroundColorMsg:
		m.darkBG = msg.IsDark()
		m.dirty = true
	case tea.ResumeMsg:
		m.dirty = true
		return tea.Batch(tea.ClearScreen, tea.RequestWindowSize, m.onTick(m.now()))
	case tickMsg:
		if msg.seq != m.tickSeq {
			return nil
		}
		return m.onTick(m.now())
	case saveMsg:
		if msg.seq == m.saveSeq {
			m.savedSeq = msg.seq
			m.Flush()
			m.dirty = true
		}
	case bellMsg:
		return tea.Raw("\a")
	case weatherMsg:
		m.onWeather(msg)
		m.dirty = true
	case systimer.ActionDoneMsg:
		m.sys.OnActionDone(msg)
		m.dirty = true
	case customize.CitiesMsg:
		m.dirty = true
		if !m.customizing {
			return nil // Customize was closed before the answer came
		}
		return m.cust.Update(msg)
	case tea.KeyPressMsg:
		m.dirty = true
		return m.handleKey(msg)
	case tea.MouseClickMsg:
		m.dirty = true
		return m.handleClick(msg)
	case tea.MouseWheelMsg:
		m.dirty = true
		return m.handleWheel(msg)
	case tea.MouseMotionMsg:
		if m.handleMotion(msg) {
			m.dirty = true
		}
	}
	return nil
}

func (m *Model) handleKey(k tea.KeyPressMsg) tea.Cmd {
	key := k.String()
	now := m.now()
	// The last-minute system warning comes first: nothing else may take its keys.
	if m.sys.Warning(now) {
		switch key {
		case "esc", "c", "enter", "space", "q", "ctrl+c":
			return m.sys.Cancel()
		}
		return nil
	}
	if key == "ctrl+z" {
		m.Flush()
		return tea.Suspend
	}
	if m.timer.Flashing(now) && m.dialog == nil {
		m.timer.StopFlash()
		if key != "ctrl+c" {
			return nil
		}
	}
	if m.dialog != nil {
		return m.dialogKey(k)
	}
	if m.help {
		switch key {
		case "up", "k":
			m.helpScroll = max(0, m.helpScroll-1)
		case "down", "j":
			m.helpScroll++
		case "pgup":
			m.helpScroll = max(0, m.helpScroll-10)
		case "pgdown":
			m.helpScroll += 10
		case "ctrl+c", "q":
			return m.quit()
		default:
			m.help = false
		}
		return nil
	}
	if m.customizing {
		if m.cust.TextKey(k) {
			return nil
		}
		if b := lookup(ScopeCustomize, key); b != nil {
			return b.Action(m)
		}
		if m.cust.PickerOpen() {
			// in a picker only quitting and help pass through
			if key != "ctrl+c" && key != "q" && key != "?" {
				return nil
			}
		}
	} else if s := m.tabScope(); s != ScopeGlobal {
		if b := lookup(s, key); b != nil && b.Action != nil {
			return b.Action(m)
		}
	}
	if m.tab == TabSystem && !m.customizing && len(key) == 1 && key[0] >= '1' && key[0] <= '5' {
		return m.sys.SelectNumber(int(key[0] - '0'))
	}
	switch key {
	case "alt+1", "alt+2", "alt+3", "alt+4":
		m.setTab(Tab(key[len(key)-1] - '1'))
		return nil
	case "[":
		m.setTab((m.tab + 3) % 4)
		return nil
	case "]":
		m.setTab((m.tab + 1) % 4)
		return nil
	case "tab":
		m.focus = nextInRing(m.zones, m.focus, 1)
		return nil
	case "shift+tab":
		m.focus = nextInRing(m.zones, m.focus, -1)
		return nil
	case "left":
		m.focus = moveSpatial(m.zones, m.focus, -1, 0)
		return nil
	case "right":
		m.focus = moveSpatial(m.zones, m.focus, 1, 0)
		return nil
	case "up":
		m.focus = moveSpatial(m.zones, m.focus, 0, -1)
		return nil
	case "down":
		m.focus = moveSpatial(m.zones, m.focus, 0, 1)
		return nil
	}
	if b := lookup(ScopeGlobal, key); b != nil && b.Action != nil {
		return b.Action(m)
	}
	return nil
}

func (m *Model) tabScope() Scope {
	switch m.tab {
	case TabTimer:
		return ScopeTimer
	case TabPomodoro:
		return ScopePomodoro
	case TabSystem:
		return ScopeSystem
	}
	return ScopeGlobal
}

func (m *Model) windowTitle(now time.Time) string {
	switch {
	case m.sys.Armed:
		return fmt.Sprintf("Tickr · %s %s", m.sys.Action, m.env.Countdown(m.sys.Remaining(now)))
	case m.timer.Running():
		return "Tickr · " + m.env.Countdown(m.timer.CD.Remaining(now))
	case m.pomo.Running():
		return fmt.Sprintf("Tickr · %s %s", m.pomo.Phase, m.env.Countdown(m.pomo.CD.Remaining(now)))
	default:
		return "Tickr"
	}
}

// View returns the cached frame unless something changed.
func (m *Model) View() tea.View {
	if !m.dirty && m.hasView {
		return m.view
	}
	m.dirty = false
	now := m.now()
	frame := m.render(now)
	m.zones = frame.Zones
	if m.focus != "" && zoneByID(m.zones, m.focus) == nil {
		m.focus = ""
	}
	v := tea.NewView(frame.String())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion
	v.WindowTitle = m.windowTitle(now)
	// Non-system themes paint the whole terminal; Bubble Tea puts the
	// terminal's own colours back on exit. System leaves them alone.
	if t := theme.ByName(m.cfg.Look.Theme); t.BG != "" {
		v.BackgroundColor = theme.Color(t.BG)
		v.ForegroundColor = theme.Color(t.FG)
	}
	m.view, m.hasView = v, true
	return v
}

// --- drawing ------------------------------------------------------------------

func (m *Model) ctx() *ui.Ctx {
	return &ui.Ctx{
		UI:    theme.NewUIForBG(m.cfg.Look.Theme, m.cfg.Look.Accent, m.darkBG),
		Hover: m.hover,
		Focus: m.focus,
		Zen:   m.zen,
	}
}

// bgSlice renders the background at full terminal dimensions (fullW×fullH) and
// slices rows [yStart : yStart+clipH]. Rendering at full size and clipping for
// the top/bottom bars guarantees Zen mode never stretches or shifts the backdrop.
func (m *Model) bgSlice(c *ui.Ctx, fullW, fullH, yStart, clipH int) ui.Block {
	col := m.cfg.Look.BackgroundColor
	custom := col != ""
	if !custom {
		col = m.cfg.Look.Color
	}
	lines := background.Render(fullW, fullH, background.Options{
		Name:        m.cfg.Look.Background,
		Color:       col,
		CustomColor: custom,
		ThemeBG:     c.UI.T.BG,
		DarkBG:      c.UI.DarkBG,
	})
	if len(lines) == 0 {
		return ui.Empty(fullW, clipH)
	}
	lo := max(0, min(len(lines), yStart))
	hi := max(lo, min(len(lines), yStart+clipH))
	clipped := make([]string, clipH)
	copy(clipped, lines[lo:hi])
	for i := hi - lo; i < clipH; i++ {
		clipped[i] = strings.Repeat(" ", fullW)
	}
	return ui.Block{Lines: clipped, W: fullW}
}

func (m *Model) hasBackground() bool {
	return m.cfg.Look.Background != "" && m.cfg.Look.Background != "none"
}

func (m *Model) render(now time.Time) ui.Block {
	w, h := m.w, m.h
	if w <= 0 || h <= 0 {
		return ui.Block{}
	}
	c := m.ctx()
	lay := computeLayout(w, h)
	if lay.tooSmall {
		// Even a tiny window shows the system warning and its Cancel button.
		if m.sys.Warning(now) {
			return ui.Place(w, h, ui.Center, ui.Center, m.sys.CompactWarning(c, now))
		}
		msg := c.Accent("Make the window bigger")
		dim := c.Dim(fmt.Sprintf("%d×%d · need %d×%d", w, h, minW, minH))
		return ui.Place(w, h, ui.Center, ui.Center, ui.VJoin(ui.Center, msg, dim, c.Faint("(timers keep running)")))
	}
	var frame ui.Block
	if m.zen {
		frame = ui.Place(w, h, ui.Center, ui.Center, m.content(c, w-2, h-1, now))
		if m.hasBackground() && !m.customizing {
			frame = ui.CompositeOver(m.bgSlice(c, w, h, 0, h), frame, 3)
		}
	} else {
		top := m.header(c, w, lay, now)
		foot := m.footer(c, w, lay)
		ch := max(1, h-top.H()-foot.H())
		padX := 4
		if w < 64 {
			padX = 2
		}
		body := ui.Place(w, ch, ui.Center, ui.Center, m.content(c, max(1, w-padX), ch, now))
		if m.hasBackground() && !m.customizing {
			body = ui.CompositeOver(m.bgSlice(c, w, h, top.H(), ch), body, 3)
		}
		frame = ui.VJoin(ui.Start, top, body, foot)
	}
	if m.customizing && m.cust.PopupOpen() {
		pb := m.cust.PopupView(c, w, h)
		px := max(0, (w-pb.W)/2)
		py := max(0, (h-pb.H())/2)
		if w >= 96 {
			// Sit over the left settings pane so the live clock preview on the
			// right stays unobstructed as you browse themes.
			px = 3
		} else if h-pb.H() > 5 {
			py = max(2, h-pb.H()-2)
		}
		frame = ui.OverlayKeepColor(frame, pb, px, py)
	}
	if now.Before(m.toastUntil) && m.toastText != "" {
		pill := lipgloss.NewStyle().Foreground(c.UI.OnAcc).Background(c.UI.Accent).Bold(true).Render(" ● " + m.toastText + " ")
		t := ui.Text(pill)
		if t.W > w-2 {
			t = ui.Place(max(1, w-2), 1, ui.Start, ui.Start, t)
		}
		y := h - 3
		if lay.footerRule && !m.zen {
			y = h - 4
		} else if m.zen {
			y = h - 2
		}
		frame = ui.Overlay(frame, t, max(0, (w-t.W)/2), max(0, y), false)
	}
	if m.help {
		hb := m.helpView(c, w, h, lay)
		frame = ui.Overlay(frame, hb, max(0, (w-hb.W)/2), max(0, (h-hb.H())/2), true)
	}
	if m.dialog != nil {
		db := m.dialogView(c, w)
		frame = ui.Overlay(frame, db, max(0, (w-db.W)/2), max(0, (h-db.H())/2), true)
	}
	// The system warning is always on top.
	if m.sys.Warning(now) {
		innerW := max(20, w-8)
		innerH := max(6, h-6)
		inner := m.sys.WarningView(c, innerW, innerH, now)
		title := lipgloss.NewStyle().Foreground(c.UI.Warn).Bold(true).Render("⚠ SYSTEM TIMER")
		bg := lipgloss.NewStyle()
		if c.UI.BG != nil {
			bg = bg.Background(c.UI.BG)
		}
		box := ui.TitledBox(ui.Place(innerW, innerH, ui.Center, ui.Center, inner),
			title, "", lipgloss.NewStyle().Foreground(c.UI.Warn), bg, 1, 0)
		frame = ui.Overlay(frame, box, max(0, (w-box.W)/2), max(0, (h-box.H())/2), true)
	}
	return frame
}

func (m *Model) content(c *ui.Ctx, w, h int, now time.Time) ui.Block {
	if m.customizing {
		return m.cust.View(c, w, h, now)
	}
	switch m.tab {
	case TabTimer:
		return m.timer.View(c, w, h, now)
	case TabPomodoro:
		return m.pomo.View(c, w, h, now)
	case TabSystem:
		return m.sys.View(c, w, h, now)
	}
	b := m.clock.View(c, w, h, now)
	return ui.Place(w, b.H(), ui.AlignOf(m.cfg.Look.Align), ui.Start, b)
}

// tabStatus is the short live readout next to a tab name ("8:31",
// "3:45 PM"), and whether it is paused.
func (m *Model) tabStatus(t Tab, now time.Time) (string, bool) {
	switch t {
	case TabTimer:
		if m.timer.Running() {
			return m.env.Countdown(m.timer.CD.Remaining(now)), m.timer.CD.State == countdown.Paused
		}
	case TabPomodoro:
		if m.pomo.Running() {
			return m.env.Countdown(m.pomo.CD.Remaining(now)), m.pomo.CD.State == countdown.Paused
		}
	case TabSystem:
		if m.sys.Armed {
			return m.env.ClockTime(m.sys.EndTime(now), false), false
		}
	}
	return "", false
}

// header is a clean architectural top bar:
//
//	Left:   ◷ tickr (hidden on narrow terminals)
//	Center: Clock · System · Pomodoro · Timer (with live running readouts)
//
// Below it sits a full-width hairline rule with a bold accent indicator
// directly beneath the active tab.
func (m *Model) header(c *ui.Ctx, w int, lay shellLayout, now time.Time) ui.Block {
	names := tabNames
	if lay.shortTabs {
		names = tabShort
	}
	type seg struct {
		b      ui.Block
		active bool
	}

	var brand ui.Block
	if lay.showBrand {
		brand = ui.Text(lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true).Render(" ◷ ") +
			lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true).Render("tickr "))
	}

	var tabs []seg
	tabsW := 0
	for i, n := range names {
		i := i
		active := Tab(i) == m.tab && !m.customizing
		nameSt := lipgloss.NewStyle().Foreground(c.UI.Dim)
		if active {
			nameSt = lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true)
		}
		id := fmt.Sprintf("tab-%d", i)
		if id == c.Hover && !active {
			nameSt = nameSt.Foreground(c.UI.Accent)
		}
		label := " "
		if lay.tabNumbers {
			numSt := lipgloss.NewStyle().Foreground(c.UI.Faint)
			if active {
				numSt = lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true)
			}
			label += numSt.Render(fmt.Sprintf("Alt+%d", i+1)) + " "
		}
		label += nameSt.Render(n)
		if st, paused := m.tabStatus(Tab(i), now); st != "" {
			stSt := lipgloss.NewStyle().Foreground(c.UI.Accent)
			if paused {
				stSt = lipgloss.NewStyle().Foreground(c.UI.Warn)
				st = "‖ " + st
			} else {
				st = "● " + st
			}
			label += " " + stSt.Render(st)
		}
		label += " "
		b := ui.Text(label).WithZone(ui.Zone{ID: id, Click: func() tea.Cmd { m.setTab(Tab(i)); return nil }})
		tabs = append(tabs, seg{b: b, active: active})
		tabsW += b.W
	}

	leftW := brand.W
	if leftW > 0 && leftW+1+tabsW > w {
		brand = ui.Block{}
		leftW = 0
	}

	var all []seg
	padLeft := 0
	if leftW+tabsW <= w {
		centerStart := max(leftW, (w-tabsW)/2)
		if centerStart+tabsW > w {
			centerStart = max(leftW, w-tabsW)
		}
		padLeft = centerStart - leftW
	}

	if brand.W > 0 {
		all = append(all, seg{b: brand})
	}
	if padLeft > 0 {
		all = append(all, seg{b: ui.Text(strings.Repeat(" ", padLeft))})
	}
	all = append(all, tabs...)

	var blocks []ui.Block
	var rule strings.Builder
	faint := lipgloss.NewStyle().Foreground(c.UI.Faint)
	acc := lipgloss.NewStyle().Foreground(c.UI.Accent)
	used := 0
	for _, s := range all {
		blocks = append(blocks, s.b)
		if used < w {
			segW := min(s.b.W, w-used)
			if s.active {
				rule.WriteString(acc.Render(strings.Repeat("━", segW)))
			} else {
				rule.WriteString(faint.Render(strings.Repeat("─", segW)))
			}
			used += segW
		}
	}
	if used < w {
		rule.WriteString(faint.Render(strings.Repeat("─", w-used)))
	}
	top := ui.HJoin(0, blocks...)
	if top.W > w {
		top = ui.Place(w, 1, ui.Start, ui.Start, top)
	}
	line := ui.Place(w, 1, ui.Start, ui.Start, ui.Text(rule.String()))
	return ui.VJoin(ui.Start, top, line)
}

// footer draws the symmetrical bottom hairline (when height allows) and a
// crisp, clickable contextual key bar anchored cleanly left/right.
func (m *Model) footer(c *ui.Ctx, w int, lay shellLayout) ui.Block {
	bar := m.keyBar(c, w)
	if !lay.footerRule {
		return bar
	}
	return ui.VJoin(ui.Start, c.Rule(w), bar)
}

// keyBar shows clickable actions for the current screen on the left and
// persistent utilities (zen, customize, help, quit) on the right.
func (m *Model) keyBar(c *ui.Ctx, w int) ui.Block {
	type hint struct {
		id    string
		k     string
		txt   string
		click func() tea.Cmd
	}
	var left, right []hint
	addScope := func(scope Scope, keep func(b Binding) bool) {
		for _, b := range Bindings {
			if b.Scope == scope && b.Short != "" && (keep == nil || keep(b)) {
				b := b
				k, _, _ := strings.Cut(b.Label, " / ")
				var click func() tea.Cmd
				if b.Action != nil {
					click = func() tea.Cmd { return b.Action(m) }
				}
				left = append(left, hint{id: b.Short, k: k, txt: b.Short, click: click})
			}
		}
	}
	globalRight := map[string]bool{"zen": true, "customize": true, "help": true, "quit": true}
	switch {
	case m.customizing && m.cust.PopupOpen():
		left = []hint{
			{id: "search", k: "type", txt: "search"},
			{id: "preview", k: "↑↓", txt: "preview"},
			{id: "use", k: "Enter", txt: "use", click: func() tea.Cmd { return m.cust.Enter() }},
			{id: "cancel", k: "Esc", txt: "cancel", click: func() tea.Cmd { m.cust.Escape(); return nil }},
		}
		right = []hint{
			{id: "quit", k: "Ctrl+C", txt: "quit", click: func() tea.Cmd { return m.quit() }},
		}
	case m.customizing && m.cust.PickerOpen():
		left = []hint{
			{id: "search", k: "type", txt: "search"},
			{id: "move", k: "↑↓←→", txt: "move"},
			{id: "group", k: "Tab", txt: "group", click: func() tea.Cmd { return m.cust.NextSection(1) }},
			{id: "use", k: "Enter", txt: "use", click: func() tea.Cmd { return m.cust.Enter() }},
			{id: "cancel", k: "Esc", txt: "cancel", click: func() tea.Cmd { m.cust.Escape(); return nil }},
		}
		right = []hint{
			{id: "quit", k: "Ctrl+C", txt: "quit", click: func() tea.Cmd { return m.quit() }},
		}
	case m.customizing:
		left = []hint{
			{id: "move", k: "↑↓", txt: "move"},
			{id: "change", k: "←→", txt: "change"},
			{id: "section", k: "Tab", txt: "section", click: func() tea.Cmd { return m.cust.NextSection(1) }},
			{id: "fonts", k: "/", txt: "fonts", click: func() tea.Cmd { return m.cust.Search() }},
			{id: "random", k: "R", txt: "random", click: func() tea.Cmd { return m.cust.Random() }},
			{id: "done", k: "Esc", txt: "done", click: func() tea.Cmd { m.setCustomize(false); return nil }},
		}
		right = []hint{
			{id: "help", k: "?", txt: "help", click: func() tea.Cmd { m.help = !m.help; m.helpScroll = 0; return nil }},
			{id: "quit", k: "q", txt: "quit", click: func() tea.Cmd { return m.quit() }},
		}
	default:
		if s := m.tabScope(); s != ScopeGlobal {
			addScope(s, nil)
		} else {
			for _, keyName := range []string{"s", "w", "b", "d", "t", "k"} {
				if b := lookup(ScopeGlobal, keyName); b != nil {
					b := b
					left = append(left, hint{
						id:    b.Short,
						k:     b.Label,
						txt:   b.Short,
						click: func() tea.Cmd { return b.Action(m) },
					})
				}
			}
		}
		for _, b := range Bindings {
			if b.Scope == ScopeGlobal && globalRight[b.Short] {
				b := b
				k, _, _ := strings.Cut(b.Label, " / ")
				right = append(right, hint{
					id:    b.Short,
					k:     k,
					txt:   b.Short,
					click: func() tea.Cmd { return b.Action(m) },
				})
			}
		}
	}

	sep := ui.Text(lipgloss.NewStyle().Foreground(c.UI.Faint).Render(" · "))
	const sepW = 3
	buildGroup := func(hs []hint, budget int) (ui.Block, int) {
		var parts []ui.Block
		used := 0
		for i, h := range hs {
			pw := ui.Width(h.k) + 1 + ui.Width(h.txt)
			if i > 0 {
				pw += sepW
			}
			if used+pw > budget {
				break
			}
			if i > 0 {
				parts = append(parts, sep)
			}
			id := "kb-" + h.id
			keySt := lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true)
			txtSt := lipgloss.NewStyle().Foreground(c.UI.Dim)
			if h.click != nil && id == c.Hover {
				keySt = lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true)
				txtSt = lipgloss.NewStyle().Foreground(c.UI.Accent)
			}
			b := ui.Text(keySt.Render(h.k) + " " + txtSt.Render(h.txt))
			if h.click != nil {
				b = b.WithZone(ui.Zone{ID: id, Click: h.click})
			}
			parts = append(parts, b)
			used += pw
		}
		if len(parts) == 0 {
			return ui.Block{}, 0
		}
		return ui.HJoin(0, parts...), used
	}

	innerW := max(1, w-2)
	rBlock, rw := buildGroup(right, innerW)
	lBlock, lw := buildGroup(left, max(0, innerW-rw-2))
	var row ui.Block
	switch {
	case lw > 0 && rw > 0:
		gap := max(2, innerW-lw-rw)
		row = ui.HJoin(0, ui.Text(" "), lBlock, ui.Text(strings.Repeat(" ", gap)), rBlock, ui.Text(" "))
	case rw > 0:
		row = ui.HJoin(0, ui.Text(" "), rBlock, ui.Text(" "))
	case lw > 0:
		row = ui.HJoin(0, ui.Text(" "), lBlock, ui.Text(" "))
	default:
		row = ui.Empty(w, 1)
	}
	return ui.Place(w, 1, ui.Start, ui.Start, row)
}

func (m *Model) helpSectionLines(c *ui.Ctx, s Scope, colW int) []string {
	keySt := lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true)
	head := lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true)
	txt := lipgloss.NewStyle().Foreground(c.UI.Text)
	const keyCol = 16
	lines := []string{head.Render(s.String())}
	for _, b := range Bindings {
		if b.Scope != s {
			continue
		}
		helpW := max(8, colW-keyCol-2)
		for i, l := range strings.Split(wrap(b.Help, helpW), "\n") {
			k := ""
			if i == 0 {
				k = b.Label
			}
			lines = append(lines, "  "+keySt.Render(fmt.Sprintf("%-*s", keyCol, k))+txt.Render(l))
		}
	}
	return lines
}

func (m *Model) helpView(c *ui.Ctx, w, h int, lay shellLayout) ui.Block {
	bg := lipgloss.NewStyle()
	if c.UI.BG != nil {
		bg = bg.Background(c.UI.BG)
	}
	title := lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true).Render(fmt.Sprintf("◷ tickr %s · Keyboard & Mouse", m.opts.Version))

	// Wide terminals get a clean 2-column cheat sheet so every shortcut is
	// visible without scrolling.
	if lay.twoColHelp {
		innerW := min(124, w-8)
		colW := (innerW - 3) / 2
		var leftLines, rightLines []string
		leftLines = append(leftLines, m.helpSectionLines(c, ScopeGlobal, colW)...)
		leftLines = append(leftLines, "")
		leftLines = append(leftLines, m.helpSectionLines(c, ScopeCustomize, colW)...)

		for _, sc := range []Scope{ScopeTimer, ScopePomodoro, ScopeSystem} {
			rightLines = append(rightLines, m.helpSectionLines(c, sc, colW)...)
			rightLines = append(rightLines, "")
		}
		head := lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true)
		txt := lipgloss.NewStyle().Foreground(c.UI.Text)
		rightLines = append(rightLines, head.Render("Mouse"))
		for _, ml := range MouseHelp {
			for _, l := range strings.Split(wrap(ml, max(8, colW-2)), "\n") {
				rightLines = append(rightLines, "  "+txt.Render(l))
			}
		}

		totalRows := max(len(leftLines), len(rightLines))
		avail := max(3, h-8)
		m.helpScroll = max(0, min(m.helpScroll, max(0, totalRows-avail)))
		end := min(totalRows, m.helpScroll+avail)

		faint := lipgloss.NewStyle().Foreground(c.UI.Faint)
		div := faint.Render(" │ ")
		var combined []string
		for i := m.helpScroll; i < end; i++ {
			l, r := "", ""
			if i < len(leftLines) {
				l = leftLines[i]
			}
			if i < len(rightLines) {
				r = rightLines[i]
			}
			l = ansi.Truncate(l, colW, "…")
			if pad := colW - ui.Width(l); pad > 0 {
				l += strings.Repeat(" ", pad)
			}
			r = ansi.Truncate(r, colW, "…")
			combined = append(combined, l+div+r)
		}
		rightBadge := c.Dim("Esc / any key closes")
		if totalRows > avail {
			rightBadge = c.Dim(fmt.Sprintf("↑↓ scroll %d/%d", m.helpScroll+1, totalRows-avail+1))
		}
		body := ui.Text(strings.Join(combined, "\n"))
		foot := c.Dim("Any key closes · ↑↓ scroll")
		if totalRows <= avail {
			foot = c.Dim("Press any key to close")
		}
		inner := ui.VJoin(ui.Start, body, ui.Spacer(1), foot, ui.Empty(colW*2+3, 0))
		box := ui.TitledBox(inner, title, rightBadge.String(), lipgloss.NewStyle().Foreground(c.UI.Accent), bg, 2, 1)
		return box.WithZone(ui.Zone{ID: "help", Click: func() tea.Cmd { m.help = false; return nil },
			Inc: func() tea.Cmd { m.helpScroll = max(0, m.helpScroll-2); return nil },
			Dec: func() tea.Cmd { m.helpScroll += 2; return nil }})
	}

	// Narrow/standard terminals: single-column scrollable list.
	textW := max(10, w-8-4)
	var lines []string
	for s := ScopeGlobal; s <= ScopeCustomize; s++ {
		lines = append(lines, m.helpSectionLines(c, s, textW)...)
		lines = append(lines, "")
	}
	head := lipgloss.NewStyle().Foreground(c.UI.Text).Bold(true)
	txt := lipgloss.NewStyle().Foreground(c.UI.Text)
	lines = append(lines, head.Render("Mouse"))
	for _, ml := range MouseHelp {
		for _, l := range strings.Split(wrap(ml, max(8, textW-2)), "\n") {
			lines = append(lines, "  "+txt.Render(l))
		}
	}
	avail := max(3, h-8)
	m.helpScroll = max(0, min(m.helpScroll, max(0, len(lines)-avail)))
	shown := lines[m.helpScroll:min(len(lines), m.helpScroll+avail)]
	more := ""
	if len(lines) > avail {
		more = fmt.Sprintf(" · ↑↓ (%d/%d)", m.helpScroll+1, len(lines)-avail+1)
	}
	foot := c.Dim(wrap("Any key closes"+more, textW))
	// Measure across all lines so scrolling never resizes the popup.
	fixedW := foot.W
	for _, l := range lines {
		fixedW = max(fixedW, ui.Width(l))
	}
	fixedW = min(fixedW, max(10, w-8))
	inner := ui.VJoin(ui.Start, ui.Text(strings.Join(shown, "\n")), ui.Spacer(1), foot, ui.Empty(fixedW, 0))
	inner.W = fixedW
	shortTitle := lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true).Render(ansi.Truncate(fmt.Sprintf("◷ tickr %s · Help", m.opts.Version), max(8, inner.W), "…"))
	box := ui.TitledBox(inner, shortTitle, "", lipgloss.NewStyle().Foreground(c.UI.Accent), bg, 1, 1)
	return box.WithZone(ui.Zone{ID: "help", Click: func() tea.Cmd { m.help = false; return nil },
		Inc: func() tea.Cmd { m.helpScroll = max(0, m.helpScroll-2); return nil },
		Dec: func() tea.Cmd { m.helpScroll += 2; return nil }})
}
