package bigtext

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSynthColon(t *testing.T) {
	ref := make([][]bool, 10)
	for y := range ref {
		ref[y] = make([]bool, 6)
		if y >= 1 && y <= 8 {
			ref[y][1], ref[y][4] = true, true
		}
	}
	px := synthColon(ref)
	if len(px) != len(ref) {
		t.Fatalf("height %d, want %d", len(px), len(ref))
	}
	on := 0
	for _, row := range px {
		for _, v := range row {
			if v {
				on++
			}
		}
	}
	if on == 0 {
		t.Fatal("colon has no ink")
	}
}

func TestCustomFonts(t *testing.T) {
	// no folder: no custom fonts, built-ins still there
	SetCustomDir(filepath.Join(t.TempDir(), "missing"))
	if n := len(ListCustomFonts()); n != 0 {
		t.Fatalf("got %d custom fonts from a missing folder", n)
	}
	if len(ListFonts()) == 0 {
		t.Fatal("no built-in fonts")
	}
	// the project's sample folder, if present
	dir := filepath.Join("..", "..", "Custom Fonts")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no Custom Fonts folder")
	}
	SetCustomDir(dir)
	defer SetCustomDir("")
	names := ListCustomFonts()
	if len(names) == 0 {
		t.Fatal("no custom fonts loaded")
	}
	all := ListFonts()
	for _, n := range names {
		if !IsCustom(n) || !Has(n) {
			t.Fatalf("%s: custom=%v has=%v", n, IsCustom(n), Has(n))
		}
		r := Fit("12:34", Options{Font: n, Scale: 1}, 200, 40)
		if r.Plain {
			t.Errorf("%s drew as plain text", n)
		}
	}
	if IsCustom(all[0]) {
		t.Error("built-in fonts should come first")
	}
}
