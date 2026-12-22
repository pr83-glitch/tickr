package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func plainLines(b Block) []string {
	out := make([]string, len(b.Lines))
	for i, l := range b.Lines {
		out[i] = ansi.Strip(l)
	}
	return out
}

func TestOverlay(t *testing.T) {
	base := Text(strings.Repeat(".", 10) + "\n" + strings.Repeat(".", 10) + "\n" + strings.Repeat(".", 10))
	base.Zones = []Zone{{ID: "under", X: 0, Y: 0, W: 10, H: 3}}
	top := Text("\x1b[31mAB\x1b[0m").WithZone(Zone{ID: "top"})
	o := Overlay(base, top, 2, 1, true)
	got := plainLines(o)
	want := []string{"..........", "..AB......", ".........."}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: %q want %q", i, got[i], want[i])
		}
	}
	if len(o.Zones) != 1 || o.Zones[0].ID != "top" || o.Zones[0].X != 2 || o.Zones[0].Y != 1 {
		t.Fatalf("zones %+v", o.Zones)
	}
}

func TestJoinZones(t *testing.T) {
	a := Text("aaa").WithZone(Zone{ID: "a"})
	b := Text("bb\nbb\nbb").WithZone(Zone{ID: "b"})
	h := HJoin(2, a, b)
	if h.W != 7 || h.H() != 3 {
		t.Fatalf("size %dx%d", h.W, h.H())
	}
	za, zb := h.Zones[0], h.Zones[1]
	if za.X != 0 || za.Y != 1 || za.W != 3 || zb.X != 5 || zb.Y != 0 || zb.H != 3 {
		t.Fatalf("zones %+v", h.Zones)
	}
	v := VJoin(Center, Text("xxxxxxxxx"), h)
	if v.Zones[0].X != 1 || v.Zones[0].Y != 2 {
		t.Fatalf("vjoin zone %+v", v.Zones[0])
	}
	p := Place(20, 10, Center, Center, v)
	z := p.Zones[0]
	if z.X != 1+5 || z.Y != 2+3 {
		t.Fatalf("place zone %+v", z)
	}
	// hit test
	if !z.Contains(z.X, z.Y) || !z.Contains(z.X+2, z.Y) || z.Contains(z.X+3, z.Y) || z.Contains(z.X, z.Y+1) {
		t.Fatal("contains wrong")
	}
}

func TestButtonZone(t *testing.T) {
	c := &Ctx{}
	called := false
	b := c.Button("go", "Start", Plain, func() tea.Cmd { called = true; return nil })
	if b.W != len(" Start ") || len(b.Zones) != 1 || !b.Zones[0].Focusable {
		t.Fatalf("%+v", b)
	}
	b.Zones[0].Click()
	if !called {
		t.Fatal("click not wired")
	}
}

func TestProgressBarMonochromeDistinct(t *testing.T) {
	c := &Ctx{}
	half := ansi.Strip(c.ProgressBar(10, 0.5, nil).String())
	if !strings.Contains(half, "━") || !strings.Contains(half, "─") {
		t.Fatalf("progress bar must distinguish filled vs remaining without color: %q", half)
	}
	pct := ansi.Strip(c.ProgressBarPct(15, 0.5, nil, true).String())
	if !strings.Contains(pct, "50%") {
		t.Fatalf("missing percentage: %q", pct)
	}
}

func TestInputCursorEditing(t *testing.T) {
	in := &Input{Value: "10:00", Max: 20}
	in.Key(tea.KeyPressMsg{Code: tea.KeyLeft})
	in.Key(tea.KeyPressMsg{Code: tea.KeyLeft})
	in.Key(tea.KeyPressMsg{Code: tea.KeyBackspace})
	in.Key(tea.KeyPressMsg{Code: ':', Text: ":"})
	in.Key(tea.KeyPressMsg{Code: tea.KeyHome})
	in.Key(tea.KeyPressMsg{Code: tea.KeyDelete})
	in.Key(tea.KeyPressMsg{Code: '2', Text: "2"})
	if in.Value != "20:00" {
		t.Fatalf("got %q, want %q", in.Value, "20:00")
	}
	in.Key(tea.KeyPressMsg{Code: tea.KeyEnd})
	in.Key(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if in.Value != "" {
		t.Fatalf("ctrl+u left %q", in.Value)
	}
}

func TestCompositeOverTransparency(t *testing.T) {
	bg := Block{Lines: []string{"\x1b[2m⣿⣿  ⣿⣿\x1b[0m"}, W: 6}
	// Plain spaces should reveal bg; solid text and bg-colored spaces stay opaque.
	fg := Block{Lines: []string{"  \x1b[31mHI\x1b[0m\x1b[44m \x1b[0m "}, W: 6, Zones: []Zone{{ID: "z"}}}
	out := CompositeOver(bg, fg, 0)
	got := ansi.Strip(out.Lines[0])
	if got != "⣿⣿HI ⣿" {
		t.Fatalf("got %q, want %q", got, "⣿⣿HI ⣿")
	}
	if len(out.Zones) != 1 || out.Zones[0].ID != "z" {
		t.Fatalf("zones lost: %+v", out.Zones)
	}
	// Halo keeps spaces between words clear of background dots.
	bg2 := Block{Lines: []string{"\x1b[2m" + strings.Repeat("⣿", 12) + "\x1b[0m"}, W: 12}
	fg2 := Block{Lines: []string{"   Hi  Yo   "}, W: 12}
	got2 := ansi.Strip(CompositeOver(bg2, fg2, 2).Lines[0])
	if got2 != "⣿  Hi  Yo  ⣿" {
		t.Fatalf("halo got %q, want %q", got2, "⣿  Hi  Yo  ⣿")
	}
}
