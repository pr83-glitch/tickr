package background

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestAllBackgroundsRenderExactSize(t *testing.T) {
	for _, k := range All {
		if k.Name == "none" {
			if got := Render(80, 24, Options{Name: "none"}); got != nil {
				t.Fatalf("none should return nil, got %d lines", len(got))
			}
			continue
		}
		for _, sz := range [][2]int{{40, 10}, {80, 24}, {120, 36}} {
			lines := Render(sz[0], sz[1], Options{Name: k.Name, Color: "#89B4FA", ThemeBG: "#1E1E2E", DarkBG: true})
			if len(lines) != sz[1] {
				t.Fatalf("%s %v: got %d lines", k.Name, sz, len(lines))
			}
			ink := 0
			for i, l := range lines {
				if w := ansi.StringWidth(l); w != sz[0] {
					t.Fatalf("%s %v line %d width %d", k.Name, sz, i, w)
				}
				if strings.TrimSpace(ansi.Strip(l)) != "" {
					ink++
				}
			}
			if ink == 0 {
				t.Fatalf("%s %v: rendered blank", k.Name, sz)
			}
		}
	}
}

func TestDefaultClockColorIsDimmerThanCustom(t *testing.T) {
	defEsc := styleEscape(Options{Name: "world-map", Color: "#FFFFFF", CustomColor: false, ThemeBG: "#000000"})
	custEsc := styleEscape(Options{Name: "world-map", Color: "#FFFFFF", CustomColor: true, ThemeBG: "#000000"})
	if defEsc == custEsc {
		t.Fatalf("expected dimmer default escape than custom escape: both %q", defEsc)
	}
	// Bright ANSI clock color (ansi:12) should step down to normal ANSI blue (34) + faint when default.
	ansiDef := styleEscape(Options{Name: "world-map", Color: "ansi:12", CustomColor: false})
	if ansiDef != "\x1b[2;34m" {
		t.Fatalf("expected dim normal blue for bright ansi default, got %q", ansiDef)
	}
}
