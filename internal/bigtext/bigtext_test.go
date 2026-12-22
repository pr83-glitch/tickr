package bigtext

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

var esc = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func visibleWidth(s string) int { return utf8.RuneCountInString(esc.ReplaceAllString(s, "")) }

func opts(font string) Options {
	return Options{Font: font, Color: "#F5A623", Gradient: true, GradientColor: "#E94E77",
		Direction: "left-right", Shadow: true, ShadowX: 1, ShadowY: 1, ShadowStyle: "medium", Scale: 1, Spacing: 1}
}

func TestFontFilter(t *testing.T) {
	fs := ListFonts()
	if len(fs) < 50 {
		t.Fatalf("only %d usable fonts", len(fs))
	}
	if !Has("pixeloidbold") {
		t.Fatal("default font missing")
	}
	if Has("no-such-font") {
		t.Fatal("unknown font reported usable")
	}
}

func TestFixedWidthDigitsAllFonts(t *testing.T) {
	for _, f := range ListFonts() {
		for _, s := range []float64{0.5, 1, 2} {
			o := opts(f)
			o.Scale = s
			a, err := Render("11:11", o)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			b, _ := Render("00:00", o)
			c, _ := Render("88:47", o)
			if a.W != b.W || a.W != c.W || a.H != b.H {
				t.Fatalf("%s @%v: widths differ 11:11=%dx%d 00:00=%dx%d 88:47=%d", f, s, a.W, a.H, b.W, b.H, c.W)
			}
			// every line has the stated width and the colon sits at the same place
			for _, l := range a.Lines {
				if visibleWidth(l) != a.W {
					t.Fatalf("%s: line width %d != %d", f, visibleWidth(l), a.W)
				}
			}
			if a.Spans[2] != b.Spans[2] {
				t.Fatalf("%s: colon moved %v vs %v", f, a.Spans[2], b.Spans[2])
			}
		}
	}
}

func TestNoControlCharsLeak(t *testing.T) {
	r, _ := Render("12:34", opts("pixeloidbold"))
	for _, l := range r.Lines {
		clean := esc.ReplaceAllString(l, "")
		if strings.ContainsAny(clean, "\x1b\a\r\n") {
			t.Fatalf("control char in %q", clean)
		}
	}
}

func TestFitStepsDown(t *testing.T) {
	o := opts("pixeloidbold")
	o.Scale = 4
	big, _ := Render("12:34:56", o)
	r := Fit("12:34:56", o, big.W, big.H)
	if r.Scale != 4 {
		t.Fatalf("should fit at 4, got %v", r.Scale)
	}
	r = Fit("12:34:56", o, big.W-1, big.H)
	if r.Scale >= 4 || r.Plain || r.W > big.W-1 {
		t.Fatalf("did not step down: %+v", r.Scale)
	}
	r = Fit("12:34:56", o, 10, 3)
	if !r.Plain || r.W != 8 {
		t.Fatalf("expected plain fallback, got scale %v plain %v", r.Scale, r.Plain)
	}
}

func TestTerminalColours(t *testing.T) {
	cases := map[string]string{"ansi:1": "\x1b[31m", "ansi:12": "\x1b[94m", "": "\x1b[39m", "#FF0000": "\x1b[38;2;255;0;0m"}
	for in, want := range cases {
		if got := fgEsc(in, ""); got != want {
			t.Errorf("fgEsc(%q) = %q, want %q", in, got, want)
		}
	}
	r, err := Render("12:34", Options{Font: "pixeloidbold", Color: "ansi:4", Gradient: true, GradientColor: "#FFFFFF", Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range r.Lines {
		if strings.Contains(l, "38;2;") {
			t.Fatal("gradient should be off when a colour is a terminal colour")
		}
	}
}
