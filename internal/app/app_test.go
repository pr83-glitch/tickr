package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tickr/internal/bigtext"
	"tickr/internal/power"
)

func newTestModel(t *testing.T, w, h int) *Model {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir+"/cfg")
	t.Setenv("XDG_STATE_HOME", dir+"/state")
	t.Setenv("XDG_RUNTIME_DIR", dir+"/run")
	now := time.Date(2026, 11, 11, 14, 32, 7, 0, time.Local)
	m := New(Options{Version: "test", FakePower: true, Now: func() time.Time { return now }})
	m.cfg.Alerts.Sound, m.cfg.Alerts.Notifications = false, false
	m.cfg.Clock.ShowWeather = false
	m.syncNotifier()
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func screen(m *Model) string {
	m.dirty = true
	return ansi.Strip(m.View().Content)
}

func key(m *Model, k string) {
	var msg tea.KeyPressMsg
	switch k {
	case "space":
		msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "right":
		msg = tea.KeyPressMsg{Code: tea.KeyRight}
	default:
		if n, ok := strings.CutPrefix(k, "alt+"); ok {
			msg = tea.KeyPressMsg{Code: []rune(n)[0], Mod: tea.ModAlt}
			break
		}
		r := []rune(k)[0]
		msg = tea.KeyPressMsg{Code: r, Text: k}
	}
	m.Update(msg)
	m.View()
}

func TestNoDuplicateKeys(t *testing.T) {
	seen := map[Scope]map[string]bool{}
	for _, b := range Bindings {
		if seen[b.Scope] == nil {
			seen[b.Scope] = map[string]bool{}
		}
		for _, k := range b.Keys {
			if seen[b.Scope][k] {
				t.Errorf("key %q used twice in scope %v", k, b.Scope)
			}
			seen[b.Scope][k] = true
		}
	}
	// tab keys must not hide global keys
	for _, s := range []Scope{ScopeTimer, ScopePomodoro, ScopeSystem} {
		for k := range seen[s] {
			if seen[ScopeGlobal][k] {
				t.Errorf("tab key %q (%v) hides a global key", k, s)
			}
		}
	}
}

func TestHelpGeneratedFromTable(t *testing.T) {
	m := newTestModel(t, 120, 80)
	key(m, "?")
	out := screen(m)
	for _, b := range Bindings {
		if !strings.Contains(out, b.Help) {
			t.Errorf("help screen misses %q", b.Help)
		}
	}
}

func TestTabsAndZen(t *testing.T) {
	m := newTestModel(t, 100, 30)
	out := screen(m)
	for _, n := range tabNames {
		if !strings.Contains(out, n) {
			t.Fatalf("tab %s missing:\n%s", n, out)
		}
	}
	if !strings.Contains(out, "Wednesday · 11 November 2026 · Week 46") {
		t.Fatalf("info line missing:\n%s", out)
	}
	key(m, "z")
	out = screen(m)
	if strings.Contains(out, "Pomodoro") || strings.Contains(out, "quit") {
		t.Fatalf("zen still shows bars:\n%s", out)
	}
	key(m, "z")
	wantTabs := []Tab{TabClock, TabSystem, TabPomodoro, TabTimer}
	for i, want := range wantTabs {
		key(m, "alt+"+string(rune('1'+i)))
		screen(m)
		if m.tab != want {
			t.Fatalf("key %d selected %v, want %v", i+1, m.tab, want)
		}
	}
}

func TestMouseClickTab(t *testing.T) {
	m := newTestModel(t, 100, 30)
	screen(m)
	var found bool
	for _, z := range m.zones {
		if z.ID == "tab-2" {
			m.Update(tea.MouseClickMsg{X: z.X + 1, Y: z.Y, Button: tea.MouseLeft})
			found = true
		}
	}
	if !found || m.tab != TabPomodoro {
		t.Fatalf("click on tab failed (found %v, tab %v)", found, m.tab)
	}
}

func TestTimerKeysAndWheel(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "alt+4")
	key(m, "+")
	if m.timer.CD.Total != 11*time.Minute {
		t.Fatal(m.timer.CD.Total)
	}
	screen(m)
	for _, z := range m.zones {
		if z.ID == "digits-min" {
			m.Update(tea.MouseWheelMsg{X: z.X, Y: z.Y, Button: tea.MouseWheelUp})
		}
	}
	if m.timer.CD.Total != 12*time.Minute {
		t.Fatalf("wheel did not add a minute: %v", m.timer.CD.Total)
	}
	key(m, "space")
	if !m.timer.Running() {
		t.Fatal("not running")
	}
	if !strings.Contains(screen(m), "Timer ● 12:00") {
		t.Fatal("running marker missing")
	}
	// quit asks first
	key(m, "q")
	if m.dialog == nil {
		t.Fatal("quit did not ask")
	}
	key(m, "esc")
	if m.dialog != nil {
		t.Fatal("dialog not closed")
	}
}

func TestFocusRingAndEnter(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "alt+4")
	key(m, "tab")
	if m.focus == "" {
		t.Fatal("tab did not focus anything")
	}
	// move to a preset and press it
	for i := 0; i < 20 && m.focus != "preset-1"; i++ {
		key(m, "tab")
	}
	if m.focus != "preset-1" {
		t.Fatalf("focus %q", m.focus)
	}
	key(m, "enter")
	if m.timer.CD.Total != time.Minute {
		t.Fatalf("enter did not press preset: %v", m.timer.CD.Total)
	}
}

func TestSystemArmConfirmAndQuit(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "alt+2")
	key(m, "space")
	if m.dialog == nil {
		t.Fatal("arm did not ask")
	}
	key(m, "enter") // default is No
	if m.sys.Armed {
		t.Fatal("Enter on the default button armed it")
	}
	key(m, "space")
	key(m, "y")
	if !m.sys.Armed {
		t.Fatal("not armed")
	}
	key(m, "q")
	if m.dialog == nil || !strings.Contains(m.dialog.Body, "quitting cancels it") {
		t.Fatal("quit protection missing")
	}
}

func TestCustomizeChangesAndSaves(t *testing.T) {
	m := newTestModel(t, 120, 40)
	key(m, "c")
	if !m.customizing {
		t.Fatal("customize not open")
	}
	before := m.cfg.Look.Theme
	key(m, "enter") // first row: Theme opens popup menu
	if !m.cust.PopupOpen() {
		t.Fatal("theme popup did not open")
	}
	if !strings.Contains(screen(m), "Choose a theme") {
		t.Fatal("theme popup title missing")
	}
	key(m, "down") // live-preview next theme
	previewed := m.cfg.Look.Theme
	if previewed == before {
		t.Fatal("theme did not live-preview")
	}
	// Previewed theme must NOT be written before Enter
	m.saveConfig()
	m.Flush()
	data, _ := os.ReadFile(m.cfgPath)
	if !strings.Contains(string(data), `theme = "`+before+`"`) {
		t.Fatal("previewed theme was prematurely saved")
	}
	// Esc cancels and restores original theme
	key(m, "esc")
	if m.cust.PopupOpen() || m.cfg.Look.Theme != before {
		t.Fatalf("esc did not cancel theme popup (open=%v theme=%q)", m.cust.PopupOpen(), m.cfg.Look.Theme)
	}
	// Re-open, move down, and Enter to confirm and save
	key(m, "enter")
	key(m, "down")
	key(m, "enter")
	if m.cust.PopupOpen() || m.cfg.Look.Theme != previewed {
		t.Fatalf("enter did not apply theme (open=%v theme=%q)", m.cust.PopupOpen(), m.cfg.Look.Theme)
	}
	m.Flush()
	data, _ = os.ReadFile(m.cfgPath)
	if !strings.Contains(string(data), m.cfg.Look.Theme) {
		t.Fatal("not saved")
	}
	key(m, "down")  // font row
	key(m, "right") // → opens the gallery too
	if !m.cust.PickerOpen() {
		t.Fatal("→ on Font did not open the gallery")
	}
	orig := m.cfg.Look.Font
	key(m, "right")
	picked := m.cfg.Look.Font
	if picked == orig {
		t.Fatal("moving in the gallery did not preview")
	}
	key(m, "esc") // restore
	if m.cfg.Look.Font != orig || m.cust.PickerOpen() {
		t.Fatal("esc did not restore font and close")
	}
	key(m, "esc")
	if m.customizing {
		t.Fatal("esc did not close")
	}
}

func TestSmallTerminal(t *testing.T) {
	m := newTestModel(t, 30, 8)
	if !strings.Contains(screen(m), "Make the window bigger") {
		t.Fatal("no small-terminal message")
	}
}

func TestDump(t *testing.T) {
	if os.Getenv("TICKR_DUMP") == "" {
		t.Skip()
	}
	w, h := 110, 32
	if os.Getenv("TICKR_DUMP") == "small" {
		w, h = 80, 24
	}
	m := newTestModel(t, w, h)
	m.cfg.Clock.ShowWeather = true
	for _, k := range []string{"", "alt+2", "space", "alt+3", "alt+4", "c", "down", "down", "down", "down", "down", "down", "down", "down", "down", "/", "esc", "z"} {
		if k != "" {
			key(m, k)
		}
		os.Stdout.WriteString("=== " + k + "\n" + screen(m) + "\n")
	}
}

// clockModel is a test model whose time can be moved with the returned pointer.
func clockModel(t *testing.T, w, h int) (*Model, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir+"/cfg")
	t.Setenv("XDG_STATE_HOME", dir+"/state")
	t.Setenv("XDG_RUNTIME_DIR", dir+"/run")
	now := time.Date(2026, 11, 11, 14, 32, 7, 0, time.Local)
	m := New(Options{Version: "test", FakePower: true, Now: func() time.Time { return now }})
	m.cfg.Alerts.Sound, m.cfg.Alerts.Notifications = false, false
	m.cfg.Clock.ShowWeather = false
	m.syncNotifier()
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m, &now
}

func TestWarningBeatsDialogs(t *testing.T) {
	m, now := clockModel(t, 100, 30)
	m.sys.Minutes = 1
	m.sys.ArmNow(*now)
	m.timer.Edit() // a text box is open when the last minute starts
	m.help = true
	*now = now.Add(time.Second)
	m.onTick(*now)
	m.dirty = true
	if m.dialog != nil || m.help {
		t.Fatal("dialog/help still covers the warning")
	}
	if !strings.Contains(screen(m), "CANCEL") {
		t.Fatal("warning not drawn")
	}
	key(m, "esc")
	if m.sys.Armed {
		t.Fatal("Esc did not cancel")
	}
}

func TestTinyWindowStillWarns(t *testing.T) {
	m, now := clockModel(t, 30, 8)
	m.sys.Minutes = 1
	m.sys.ArmNow(*now)
	m.dirty = true
	if !strings.Contains(screen(m), "CANCEL") {
		t.Fatal("no warning in a tiny window")
	}
	key(m, "q")
	if m.sys.Armed {
		t.Fatal("q did not cancel")
	}
}

func TestPreviewFontNotSaved(t *testing.T) {
	m, _ := clockModel(t, 120, 40)
	orig := m.cfg.Look.Font
	key(m, "c")
	key(m, "/") // font gallery
	key(m, "down")
	if m.cfg.Look.Font == orig {
		t.Fatal("no preview")
	}
	m.saveConfig() // some other save while previewing
	m.Flush()
	data, _ := os.ReadFile(m.cfgPath)
	if !strings.Contains(string(data), `font = "`+orig+`"`) {
		t.Fatal("previewed font was saved")
	}
}

func TestHelpFitsNarrowWindow(t *testing.T) {
	m, _ := clockModel(t, 40, 30)
	key(m, "?")
	for i, l := range strings.Split(screen(m), "\n") {
		if w := ansi.StringWidth(l); w > 40 {
			t.Fatalf("line %d is %d wide", i, w)
		}
	}
	if !strings.Contains(screen(m), "╭") {
		t.Fatal("help box border missing")
	}
}

func TestEscLeavesZenAtOnce(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	key(m, "z")
	key(m, "tab")
	key(m, "esc")
	if m.zen {
		t.Fatal("needed a second Esc")
	}
}

func TestFontGallerySearchAndPick(t *testing.T) {
	m, _ := clockModel(t, 120, 40)
	key(m, "c")
	key(m, "/")
	out := screen(m)
	if !strings.Contains(out, "Choose a font") || !strings.Contains(out, "╭─ ") {
		t.Fatalf("gallery not drawn:\n%s", out)
	}
	for _, r := range "pixel" {
		key(m, string(r))
	}
	if !strings.Contains(m.cfg.Look.Font, "pixel") {
		t.Fatalf("search did not select a match: %q", m.cfg.Look.Font)
	}
	key(m, "q") // q types into the search instead of quitting
	if !m.cust.PickerOpen() {
		t.Fatal("q closed the gallery")
	}
	key(m, "esc") // clears the search
	if !m.cust.PickerOpen() {
		t.Fatal("first Esc should only clear the search")
	}
	key(m, "right")
	want := m.cfg.Look.Font
	key(m, "enter")
	if m.cust.PickerOpen() || m.cfg.Look.Font != want {
		t.Fatal("enter did not keep the font")
	}
	m.Flush()
	data, _ := os.ReadFile(m.cfgPath)
	if !strings.Contains(string(data), `font = "`+want+`"`) {
		t.Fatal("picked font not saved")
	}
}

func TestLeadingZeroAnd12h(t *testing.T) {
	m, now := clockModel(t, 120, 40)
	*now = time.Date(2026, 11, 11, 9, 5, 0, 0, time.Local)
	m.cfg.Clock.Seconds = false
	if m.cfg.Clock.Hour24 {
		t.Fatal("12-hour should be the default")
	}
	if m.env.Countdown(5*time.Minute) != "5:00" {
		t.Fatal(m.env.Countdown(5 * time.Minute))
	}
	m.cfg.Clock.LeadingZero = true
	if m.env.ClockTime(*now, false) != "09:05 AM" || m.env.Countdown(5*time.Minute) != "05:00" {
		t.Fatal(m.env.ClockTime(*now, false), m.env.Countdown(5*time.Minute))
	}
}

func TestLayoutFits(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {60, 18}, {80, 24}, {100, 30}, {120, 40}, {200, 50}} {
		m, _ := clockModel(t, size[0], size[1])
		for _, k := range []string{"", "alt+2", "alt+3", "alt+4", "?", "esc", "c", "/"} {
			if k != "" {
				key(m, k)
			}
			lines := strings.Split(screen(m), "\n")
			if len(lines) != size[1] {
				t.Fatalf("%v after %q: %d lines", size, k, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Fatalf("%v after %q: line %d is %d wide:\n%s", size, k, i, w, l)
				}
			}
		}
	}
}

func TestTwoColumnHelpAndWindowTitle(t *testing.T) {
	m, _ := clockModel(t, 110, 32)
	if m.View().WindowTitle != "Tickr" {
		t.Fatalf("idle title = %q", m.View().WindowTitle)
	}
	key(m, "alt+4")
	key(m, "space")
	if !strings.Contains(m.View().WindowTitle, "10:00") {
		t.Fatalf("running timer title = %q", m.View().WindowTitle)
	}
	key(m, "?")
	out := screen(m)
	// Two-column help uses a vertical divider between columns
	if !strings.Contains(out, " │ ") || !strings.Contains(out, "╭─ ") {
		t.Fatalf("expected 2-column titled help at 110x32:\n%s", out)
	}
	key(m, "esc")
	if m.help {
		t.Fatal("help did not close")
	}
}

func TestZenMinimalSystemPomodoroTimer(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	// System in Zen: keeps top status ("Shutdown at ...") and digits, hides Action/When/Start
	key(m, "alt+2")
	key(m, "z")
	out := screen(m)
	if !strings.Contains(out, "Shutdown at") {
		t.Fatalf("system zen missing top status:\n%s", out)
	}
	for _, hidden := range []string{"Action", "When", "Start Shutdown", "FAKE MODE"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("system zen should hide %q:\n%s", hidden, out)
		}
	}
	// Pomodoro in Zen: keeps FOCUS + Round 1 of 4, hides buttons/done today
	key(m, "alt+3")
	out = screen(m)
	if !strings.Contains(out, "FOCUS") || !strings.Contains(out, "Round 1 of 4") {
		t.Fatalf("pomodoro zen missing top status:\n%s", out)
	}
	for _, hidden := range []string{"Start", "Skip", "Reset", "done today"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("pomodoro zen should hide %q:\n%s", hidden, out)
		}
	}
	// Timer in Zen: keeps TIMER status, hides buttons and presets
	key(m, "alt+4")
	out = screen(m)
	if !strings.Contains(out, "TIMER") {
		t.Fatalf("timer zen missing top status:\n%s", out)
	}
	for _, hidden := range []string{"Start", "Reset", "25m", "60m"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("timer zen should hide %q:\n%s", hidden, out)
		}
	}
}

func TestWorldMapToggle(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	hasBraille := func(s string) bool {
		for _, r := range s {
			if r >= 0x2801 && r <= 0x28FF {
				return true
			}
		}
		return false
	}
	if !hasBraille(screen(m)) {
		t.Fatal("expected world map braille background by default")
	}
	m.cfg.Look.Background = "none"
	if hasBraille(screen(m)) {
		t.Fatal("background still drawn when set to none")
	}
	// Verify all other backgrounds render cleanly without overflowing.
	for _, bg := range []string{"mountains", "waves", "topography", "starfield", "grid"} {
		m.cfg.Look.Background = bg
		lines := strings.Split(screen(m), "\n")
		if len(lines) != 30 {
			t.Fatalf("bg %s: got %d lines", bg, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > 100 {
				t.Fatalf("bg %s line %d overflowed: %d", bg, i, w)
			}
		}
	}
}

func TestHeaderMinimalAndFooterClickable(t *testing.T) {
	m, _ := clockModel(t, 110, 32)
	out := screen(m)
	topLine := strings.Split(out, "\n")[0]
	if strings.Contains(topLine, "Customize") || strings.Contains(topLine, "?") {
		t.Fatalf("top bar should not contain Customize or ?: %q", topLine)
	}
	// Clicking bottom-bar "s secs" toggles seconds
	before := m.cfg.Clock.Seconds
	var clicked bool
	for _, z := range m.zones {
		if z.ID == "kb-secs" {
			m.Update(tea.MouseClickMsg{X: z.X + 1, Y: z.Y, Button: tea.MouseLeft})
			clicked = true
			break
		}
	}
	if !clicked || m.cfg.Clock.Seconds == before {
		t.Fatalf("clicking bottom-bar secs failed (clicked=%v, secs=%v)", clicked, m.cfg.Clock.Seconds)
	}
	// Clicking bottom-bar "c customize" opens Customize
	screen(m)
	clicked = false
	for _, z := range m.zones {
		if z.ID == "kb-customize" {
			m.Update(tea.MouseClickMsg{X: z.X + 1, Y: z.Y, Button: tea.MouseLeft})
			clicked = true
			break
		}
	}
	if !clicked || !m.customizing {
		t.Fatalf("clicking bottom-bar customize failed (clicked=%v, customizing=%v)", clicked, m.customizing)
	}
}

func TestZenDoesNotStretchBackground(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	m.cfg.Look.Background = "world-map"
	normalLines := strings.Split(screen(m), "\n")
	key(m, "z")
	zenLines := strings.Split(screen(m), "\n")
	// Row 4 is below the 2-row header and well above the centered clock, so
	// normal and zen must have identical world-map pixels at row 4 (no stretch).
	if normalLines[4] != zenLines[4] {
		t.Fatalf("background shifted/stretched in zen mode:\nnormal: %q\nzen:    %q", normalLines[4], zenLines[4])
	}
}

func TestHelpFixedWidthOnScroll(t *testing.T) {
	// Tall single-column scrollable help (matches 160x54 terminals)
	m, _ := clockModel(t, 140, 54)
	key(m, "?")
	boxWidth := func(out string) int {
		for _, l := range strings.Split(out, "\n") {
			if i := strings.Index(l, "╭"); i >= 0 {
				if j := strings.Index(l, "╮"); j > i {
					return ansi.StringWidth(l[i : j+len("╮")])
				}
			}
		}
		return 0
	}
	w0 := boxWidth(screen(m))
	if w0 == 0 {
		t.Fatal("help box border not found")
	}
	for i := 0; i < 15; i++ {
		key(m, "down")
		if wi := boxWidth(screen(m)); wi != w0 {
			t.Fatalf("help box width changed on scroll step %d: %d -> %d", i+1, w0, wi)
		}
	}
}

func TestToggleBackgroundShortcut(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	m.cfg.Look.Background = "mountains"
	key(m, "b")
	if m.cfg.Look.Background != "none" {
		t.Fatalf("b did not disable background: %q", m.cfg.Look.Background)
	}
	key(m, "b")
	if m.cfg.Look.Background != "mountains" {
		t.Fatalf("b did not restore previous background: %q", m.cfg.Look.Background)
	}
}

func TestZenClosesCustomize(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	key(m, "c")
	if !m.customizing {
		t.Fatal("customize did not open")
	}
	key(m, "z")
	if !m.zen || m.customizing {
		t.Fatalf("expected zen=true customizing=false, got zen=%v customizing=%v", m.zen, m.customizing)
	}
	key(m, "c")
	if m.zen || !m.customizing {
		t.Fatalf("expected zen=false customizing=true, got zen=%v customizing=%v", m.zen, m.customizing)
	}
}

func TestInputDialogCursorEditing(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	key(m, "alt+4")
	key(m, "e")
	if m.dialog == nil || m.dialog.Input == nil {
		t.Fatal("input dialog did not open")
	}
	for _, r := range "15" {
		key(m, string(r))
	}
	// Move left and insert '2' -> "125" then backspace -> "15"? Actually insert '0' -> "105"
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	key(m, "0")
	if m.dialog.Input.Value != "105" {
		t.Fatalf("cursor insert failed: %q", m.dialog.Input.Value)
	}
	key(m, "enter")
	if m.dialog != nil || m.timer.CD.Total != 105*time.Minute {
		t.Fatalf("dialog=%v total=%v", m.dialog, m.timer.CD.Total)
	}
}

func TestFontGalleryCustomGroup(t *testing.T) {
	dir := filepath.Join("..", "..", "Custom Fonts")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no Custom Fonts folder")
	}
	bigtext.SetCustomDir(dir)
	defer bigtext.SetCustomDir("")
	m, _ := clockModel(t, 120, 40)
	key(m, "c")
	key(m, "/")
	if out := screen(m); !strings.Contains(out, "Built-in") || !strings.Contains(out, "Custom") {
		t.Fatalf("group tabs missing:\n%s", out)
	}
	if bigtext.IsCustom(m.cfg.Look.Font) {
		t.Fatal("gallery should open on the built-in group")
	}
	key(m, "tab")
	if !bigtext.IsCustom(m.cfg.Look.Font) {
		t.Fatalf("Tab did not switch to custom fonts: %q", m.cfg.Look.Font)
	}
	want := m.cfg.Look.Font
	key(m, "enter")
	if m.cust.PickerOpen() || m.cfg.Look.Font != want {
		t.Fatal("custom font not kept")
	}
	key(m, "/")
	key(m, "tab") // reopens on the custom group; Tab goes back
	if bigtext.IsCustom(m.cfg.Look.Font) {
		t.Fatal("Tab did not switch back to built-in fonts")
	}
}

func TestSystemNumberKeysAndHiddenAction(t *testing.T) {
	m, _ := clockModel(t, 100, 30)
	m.sys.Actions = power.All
	key(m, "alt+2")
	for k, want := range map[string]power.Action{"1": power.Logout, "2": power.Suspend, "3": power.Reboot, "4": power.Shutdown, "5": power.Hibernate} {
		key(m, k)
		if m.tab != TabSystem || m.sys.Action != want {
			t.Fatalf("key %s: tab %v action %v, want %v", k, m.tab, m.sys.Action, want)
		}
	}
	// an unavailable action must not shift the other keys
	m.sys.Actions = []power.Action{power.Suspend, power.Reboot, power.Shutdown}
	key(m, "2")
	key(m, "1")
	if m.sys.Action != power.Suspend {
		t.Fatalf("unavailable key changed the action to %v", m.sys.Action)
	}
	key(m, "+")
	if m.sys.Minutes != 35 {
		t.Fatalf("+ gave %d minutes", m.sys.Minutes)
	}
	if out := screen(m); !strings.Contains(out, "Action") || !strings.Contains(out, "+5m") {
		t.Fatalf("controls missing:\n%s", out)
	}
	key(m, "space")
	key(m, "y")
	key(m, "4")
	if out := screen(m); !m.sys.Armed || m.sys.Action != power.Suspend || strings.Contains(out, "Action") || !strings.Contains(out, "Cancel Suspend") {
		t.Fatalf("started view wrong:\n%s", out)
	}
	key(m, "r")
	if !strings.Contains(screen(m), "Action") {
		t.Fatal("Action row did not come back after cancel")
	}
}
