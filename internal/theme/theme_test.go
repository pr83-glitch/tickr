package theme

import (
	"testing"

	"tickr/internal/config"
)

func TestFifteenThemesSystemFirst(t *testing.T) {
	if len(Themes) != 15 {
		t.Fatalf("want 15 themes, got %d", len(Themes))
	}
	if Themes[0].Name != "system" || Themes[0].BG != "" {
		t.Fatal("System must be first and keep the terminal background")
	}
	seen := map[string]bool{}
	for _, th := range Themes {
		if seen[th.Name] {
			t.Fatalf("duplicate theme %q", th.Name)
		}
		seen[th.Name] = true
		for _, c := range []string{th.BG, th.FG, th.Dim, th.Faint, th.Hover, th.Acc, th.Warn, th.Calm, th.Clock, th.Gradient, th.Calm2, th.Warn2} {
			if !config.ValidColor(c) {
				t.Fatalf("%s: bad colour %q", th.Name, c)
			}
		}
	}
}

func TestDefaultConfigIsSystem(t *testing.T) {
	c := config.Default()
	c.Normalize()
	if c.Look.Theme != "system" || c.Look.Accent != "" {
		t.Fatalf("default theme %q accent %q", c.Look.Theme, c.Look.Accent)
	}
	c.Look.Theme = "ember" // old preset name
	c.Normalize()
	if c.Look.Theme != "system" {
		t.Fatalf("unknown theme kept: %q", c.Look.Theme)
	}
}

func TestApply(t *testing.T) {
	l := config.Default().Look
	l.Accent = "#123456"
	Apply(&l, "nord")
	if l.Theme != "nord" || l.Color != "#8FBCBB" || !l.Gradient || l.Accent != "" {
		t.Fatalf("apply nord: %+v", l)
	}
	Apply(&l, "system")
	if l.Color != "ansi:4" || l.Gradient {
		t.Fatalf("apply system: %+v", l)
	}
}
