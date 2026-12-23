package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/config"
	"tickr/internal/customize"
	"tickr/internal/power"
	"tickr/internal/systimer"
	"tickr/internal/weather"
)

func saved(t *testing.T, m *Model) config.Config {
	t.Helper()
	m.saveConfig()
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(m.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// City results must not replace an open theme or font picker: its preview
// would stay on screen and never be saved.
func TestCityResultsWaitForPicker(t *testing.T) {
	cities := customize.CitiesMsg{Query: "Paris", Places: []weather.Place{{Name: "Paris", Lat: 48.85, Lon: 2.35}}}
	for _, open := range []string{"enter", "/"} { // theme menu, font gallery
		m := newTestModel(t, 120, 40)
		look := m.cfg.Look
		key(m, "c")
		key(m, open)
		key(m, "down")
		m.Update(cities)
		key(m, "esc")
		if m.cfg.Look != look {
			t.Fatal("Esc did not undo the preview")
		}
		if !m.cust.PickerOpen() {
			t.Fatal("city results not shown after the picker closed")
		}
		key(m, "enter")
		m.cfg.Look.Color = "#112233"
		c := saved(t, m)
		if c.Look.Color != "#112233" || c.Weather.City != "Paris" {
			t.Fatalf("not saved: %+v %+v", c.Look, c.Weather)
		}
	}
	// Closing Customize drops results, before or after they arrive.
	m := newTestModel(t, 120, 40)
	key(m, "c")
	key(m, "/")
	m.Update(cities)
	m.setTab(TabClock)
	m.Update(cities)
	if m.cust.PickerOpen() {
		t.Fatal("late city results opened a list outside Customize")
	}
}

func TestTwoWindowsKeepEachOthersChanges(t *testing.T) {
	a := newTestModel(t, 100, 30)
	b := New(a.opts)
	for range 2 { // A finishes two focus rounds
		a.pomo.DoneToday(a.now())
		a.state.PomodoroToday++
		a.saveState()
	}
	b.pomo.DoneToday(b.now())
	b.saveState() // e.g. a weather refresh
	if n := config.LoadState(a.statePath).PomodoroToday; n != 2 {
		t.Fatalf("count %d, want 2", n)
	}
	b.state.PomodoroToday++
	b.saveState()
	if n := config.LoadState(a.statePath).PomodoroToday; n != 3 {
		t.Fatalf("count %d, want 3", n)
	}
	a.cfg.Clock.Hour24 = true
	saved(t, a)
	b.cfg.Clock.ShowDay = false
	if c := saved(t, b); !c.Clock.Hour24 || c.Clock.ShowDay {
		t.Fatalf("a change was lost: %+v", c.Clock)
	}
	a.cfg.Clock.Hour24 = false // changing it back counts too
	if c := saved(t, a); c.Clock.Hour24 || c.Clock.ShowDay {
		t.Fatalf("a change was lost: %+v", c.Clock)
	}
}

func TestMissingFontChoiceIsKept(t *testing.T) {
	m := newTestModel(t, 120, 40)
	m.cfg.Look.Font = "not-here-today"
	saved(t, m)
	n := New(m.opts)
	n.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if n.cfg.Look.Font != config.DefaultFont {
		t.Fatal("no fallback font")
	}
	n.cfg.Clock.ShowDay = false
	if c := saved(t, n); c.Look.Font != "not-here-today" || c.Clock.ShowDay {
		t.Fatalf("font on disk %q", c.Look.Font)
	}
	// picking the fallback font by hand does save it
	key(n, "c")
	key(n, "/")
	key(n, "enter")
	if c := saved(t, n); c.Look.Font != config.DefaultFont {
		t.Fatalf("picked font not saved: %q", c.Look.Font)
	}
}

func TestConfigSymlinkIsKept(t *testing.T) {
	m := newTestModel(t, 100, 30)
	real := filepath.Join(t.TempDir(), "dotfiles.toml")
	if err := os.Rename(m.cfgPath, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, m.cfgPath); err != nil {
		t.Skip(err)
	}
	m.cfg.Clock.Hour24 = true
	saved(t, m)
	if st, err := os.Lstat(m.cfgPath); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced")
	}
	if c, _ := config.Load(real); !c.Clock.Hour24 {
		t.Fatal("the linked file was not updated")
	}
}

func TestFlashDoesNotEatCancelClick(t *testing.T) {
	m, now := clockModel(t, 100, 30)
	m.sys.Action, m.sys.Mode, m.sys.Minutes = power.Suspend, systimer.In, 1
	m.sys.ArmNow(*now)
	m.timer.StartWith(time.Second)
	*now = now.Add(2 * time.Second)
	m.onTick(*now)
	m.View()
	if !m.timer.Flashing(*now) {
		t.Fatal("timer is not flashing")
	}
	z := zoneByID(m.zones, "warn-cancel")
	m.Update(tea.MouseClickMsg{X: z.X + 1, Y: z.Y, Button: tea.MouseLeft})
	if m.sys.Armed {
		t.Fatal("the first click did not cancel")
	}
}

func TestSystemButtonVisibleInShortWindows(t *testing.T) {
	for _, w := range []int{40, 50, 57, 64, 80, 120} {
		for _, h := range []int{10, 11, 12, 14, 18} {
			m := newTestModel(t, w, h)
			key(m, "alt+2")
			if zoneByID(m.zones, "arm") == nil {
				t.Errorf("%dx%d: no Start button", w, h)
			}
			m.sys.ArmNow(m.now())
			m.dirty = true
			m.View()
			if zoneByID(m.zones, "cancel") == nil {
				t.Errorf("%dx%d: no Cancel button", w, h)
			}
		}
	}
}
