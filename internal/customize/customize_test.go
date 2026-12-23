package customize

import (
	"testing"

	"tickr/internal/bigtext"
	"tickr/internal/config"
	"tickr/internal/ui"
)

// Gallery tiles must show the font, not plain text.
func TestSamplesFitTiles(t *testing.T) {
	o := ui.LookOptions(config.Default().Look)
	fonts := bigtext.ListFonts()
	// tile sizes: a standard 80×24 window has 5 lines, taller ones up to 8
	for _, sz := range []struct{ w, h, maxPlain int }{{32, 8, 0}, {40, 8, 0}, {32, 5, 16}} {
		w, plain, full := sz.w, 0, 0
		for _, f := range fonts {
			o.Font = f
			r := fitSample(o, w, sz.h)
			if r.W > w || r.H > sz.h {
				t.Errorf("%s does not fit", f)
			}
			if r.Plain {
				plain++
			}
			if !r.Plain && len(r.Spans) == len(sampleText) {
				full++
			}
		}
		t.Logf("width %d height %d: %d full, %d plain of %d", w, sz.h, full, plain, len(fonts))
		if plain > sz.maxPlain {
			t.Errorf("width %d: %d of %d fonts shown as plain text", w, plain, len(fonts))
		}
	}
}
