package bigtext

// Custom fonts: .ttf / .otf files in a folder (see config.FontsDir). Each
// digit is drawn with the font at its native pixel size and turned into the
// same block glyphs the built-in fonts use, so colours, gradients, shadows
// and sizes work the same. Pixel fonts give crisp results; other fonts are
// drawn at a small size and come out blocky.

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/paulilaaso/bit/ansifonts"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

var (
	customDir    string
	customFonts  = map[string]*ansifonts.Font{}
	customNames  []string
	customLoaded bool
)

// SetCustomDir sets the folder with custom fonts and forgets earlier lists.
// Call it before the fonts are first used.
func SetCustomDir(dir string) {
	mu.Lock()
	defer mu.Unlock()
	customDir = dir
	customFonts = map[string]*ansifonts.Font{}
	customNames = nil
	customLoaded = false
	usable, usableOK = nil, false
	faces = map[faceKey]*face{}
	cache = map[string]Result{}
}

// CustomDir is the folder custom fonts are read from.
func CustomDir() string {
	mu.Lock()
	defer mu.Unlock()
	return customDir
}

// IsCustom reports whether name is a custom (user-added) font.
func IsCustom(name string) bool {
	mu.Lock()
	defer mu.Unlock()
	loadCustomFonts()
	_, ok := customFonts[name]
	return ok
}

// ListCustomFonts returns the sorted names of usable custom fonts.
func ListCustomFonts() []string {
	mu.Lock()
	defer mu.Unlock()
	loadCustomFonts()
	return customNames
}

// loadCustomFonts reads every font file once. Files that cannot draw a
// clock (no digits or no ':') are skipped. Caller holds mu.
func loadCustomFonts() {
	if customLoaded {
		return
	}
	customLoaded = true
	if customDir == "" {
		return
	}
	entries, err := os.ReadDir(customDir)
	if err != nil {
		return
	}
	var files []string
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !e.IsDir() && (ext == ".ttf" || ext == ".otf") {
			files = append(files, e.Name())
		}
	}
	// .ttf before .otf, so a font shipped as both is only listed once
	sort.Slice(files, func(i, j int) bool {
		bi, bj := strings.ToLower(files[i]), strings.ToLower(files[j])
		if strip(bi) != strip(bj) {
			return bi < bj
		}
		return strings.HasSuffix(bi, ".ttf")
	})
	seen := map[string]bool{}
	for _, fn := range files {
		name := strip(fn)
		if seen[strings.ToLower(name)] {
			continue
		}
		f, err := loadCustom(filepath.Join(customDir, fn), name)
		if err != nil || !supports(f) {
			continue
		}
		seen[strings.ToLower(name)] = true
		customFonts[name] = f
		customNames = append(customNames, name)
	}
	sort.Slice(customNames, func(i, j int) bool {
		return strings.ToLower(customNames[i]) < strings.ToLower(customNames[j])
	})
}

func strip(fn string) string { return strings.TrimSuffix(fn, filepath.Ext(fn)) }

// loadCustom draws the clock characters of one font file as block glyphs.
func loadCustom(path, name string) (*ansifonts.Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	ppem, off, ok := gridSize(f)
	if !ok {
		ppem, off = nativeSize(f), fixed.Point26_6{}
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: ppem, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	glyphs := map[rune][][]bool{}
	var ref [][]bool
	for _, r := range "0123456789:" {
		px, ok := drawGlyph(face, r, off)
		if r == '0' {
			ref = px
		}
		if !ok && r == ':' && ref != nil {
			px, ok = synthColon(ref), true // some pixel fonts have no ':'
		}
		if ok {
			glyphs[r] = px
		}
	}
	// a pixel is one cell wide and half a row tall (about square). Small
	// fonts are drawn twice as big so they match the built-in fonts.
	k := 1.0
	if ref != nil && inkHeight(ref) <= 10 {
		k = 2
	}
	chars := map[string][]string{}
	for r, px := range glyphs {
		chars[string(r)] = fromPixels(scalePixels(px, k))
	}
	author := nameOf(f, sfnt.NameIDDesigner, sfnt.NameIDManufacturer)
	if author == "" {
		author = "unknown"
	}
	return &ansifonts.Font{Name: name, FontData: ansifonts.FontData{
		Name: name, Author: author, License: "custom font", Characters: chars,
	}}, nil
}

func nameOf(f *sfnt.Font, ids ...sfnt.NameID) string {
	var buf sfnt.Buffer
	for _, id := range ids {
		if s, err := f.Name(&buf, id); err == nil && strings.TrimSpace(s) != "" {
			s = strings.TrimSpace(s)
			if len([]rune(s)) > 40 {
				s = string([]rune(s)[:39]) + "…"
			}
			return s
		}
	}
	return ""
}

// drawGlyph renders one character into a pixel grid of the face's full line
// height (so all characters share a baseline).
// off shifts the pen so the font's pixel grid lines up with real pixels.
func drawGlyph(face font.Face, r rune, off fixed.Point26_6) ([][]bool, bool) {
	adv, ok := face.GlyphAdvance(r)
	if !ok {
		return nil, false
	}
	m := face.Metrics()
	asc, desc := m.Ascent.Ceil(), m.Descent.Ceil()
	w, h := adv.Ceil()+2, asc+desc
	if w <= 0 || h <= 0 || w > 400 || h > 400 {
		return nil, false
	}
	img := image.NewAlpha(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: img, Src: image.Opaque, Face: face, Dot: fixed.P(1, asc).Add(off)}
	d.DrawString(string(r))
	px := make([][]bool, h)
	ink := false
	for y := range px {
		px[y] = make([]bool, w)
		for x := range px[y] {
			if img.AlphaAt(x, y).A >= 128 {
				px[y][x] = true
				ink = true
			}
		}
	}
	return px, ink
}

// nativeSize finds the smallest size at which the digits are drawn without
// grey (anti-aliased) edge pixels: the pixel size a pixel font was made for.
// Other fonts get a small fixed size.
func nativeSize(f *sfnt.Font) float64 {
	for ppem := 5; ppem <= 40; ppem++ {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(ppem), DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			continue
		}
		inked, grey, tall := 0, 0, 0
		for _, r := range "0123456789" {
			adv, ok := face.GlyphAdvance(r)
			if !ok {
				continue
			}
			m := face.Metrics()
			asc := m.Ascent.Ceil()
			w, h := adv.Ceil()+2, asc+m.Descent.Ceil()
			if w <= 0 || h <= 0 || w > 400 || h > 400 {
				continue
			}
			img := image.NewAlpha(image.Rect(0, 0, w, h))
			d := font.Drawer{Dst: img, Src: image.Opaque, Face: face, Dot: fixed.P(1, asc)}
			d.DrawString(string(r))
			top, bot := -1, -1
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					a := img.AlphaAt(x, y).A
					if a > 0 {
						inked++
						if a > 16 && a < 240 {
							grey++
						}
						if top < 0 {
							top = y
						}
						bot = y
					}
				}
			}
			if top >= 0 {
				tall = max(tall, bot-top+1)
			}
		}
		face.Close()
		if inked > 0 && tall >= 5 && float64(grey) <= 0.03*float64(inked) {
			return float64(ppem)
		}
	}
	return 16 // no pixel grid: draw big enough to keep the shapes
}

// inkHeight is the number of rows between the first and last inked row.
func inkHeight(px [][]bool) int {
	top, bot := -1, -1
	for y, row := range px {
		if slices.Contains(row, true) {
			if top < 0 {
				top = y
			}
			bot = y
		}
	}
	if top < 0 {
		return 0
	}
	return bot - top + 1
}

// synthColon draws a plain ':' as tall as the ink of ref (the digit 0).
func synthColon(ref [][]bool) [][]bool {
	top, bot, left, right := -1, -1, len(ref[0]), -1
	for y, row := range ref {
		for x, on := range row {
			if on {
				if top < 0 {
					top = y
				}
				bot = y
				left, right = min(left, x), max(right, x)
			}
		}
	}
	px := make([][]bool, len(ref))
	inkH := bot - top + 1
	dot := max(1, min(inkH/5, (right-left+1)/3))
	w := dot + 2
	for y := range px {
		px[y] = make([]bool, w)
	}
	for _, c := range []int{top + inkH/4, top + inkH*3/4} {
		for y := c - dot/2; y < c-dot/2+dot; y++ {
			if y < 0 || y >= len(px) {
				continue
			}
			for x := 1; x <= dot; x++ {
				px[y][x] = true
			}
		}
	}
	return px
}

// gridSize reads the digit outlines of a pixel font and finds the size of
// one of its pixels: the largest step that (nearly) all outline points sit
// on. It returns the matching font size and the pen offset that puts the
// grid on whole pixels. ok is false for fonts without a clear grid.
func gridSize(f *sfnt.Font) (ppem float64, off fixed.Point26_6, ok bool) {
	upm := int(f.UnitsPerEm())
	var buf sfnt.Buffer
	var xs, ys []int
	steps := map[int]bool{}
	for _, r := range "0123456789" {
		idx, err := f.GlyphIndex(&buf, r)
		if err != nil || idx == 0 {
			continue
		}
		// at size upm, one font unit is 1/64 of a 26.6 pixel
		segs, err := f.LoadGlyph(&buf, idx, fixed.I(upm), nil)
		if err != nil {
			continue
		}
		var px, py int
		for _, sg := range segs {
			x, y := int(sg.Args[0].X)/64, int(sg.Args[0].Y)/64
			if sg.Op == sfnt.SegmentOpLineTo {
				if d := abs(x - px); d > 0 {
					steps[d] = true
				}
				if d := abs(y - py); d > 0 {
					steps[d] = true
				}
			}
			if sg.Op == sfnt.SegmentOpMoveTo || sg.Op == sfnt.SegmentOpLineTo {
				xs, ys = append(xs, x), append(ys, y)
			}
			px, py = x, y
		}
	}
	if len(xs) < 20 {
		return 0, off, false
	}
	best := 0
	var bx, by int
	for u := range steps {
		if u < max(1, upm/64) || u > max(1, upm/5) || u <= best {
			continue
		}
		fx, rx := fit(xs, u)
		fy, ry := fit(ys, u)
		if fx >= 0.95 && fy >= 0.95 {
			best, bx, by = u, rx, ry
		}
	}
	if best == 0 {
		return 0, off, false
	}
	// pen.X + rx/u must be whole; glyph y grows up, the screen grows down
	off = fixed.Point26_6{
		X: -fixed.Int26_6(bx * 64 / best),
		Y: fixed.Int26_6(by * 64 / best),
	}
	return float64(upm) / float64(best), off, true
}

// fit returns the share of values that sit on a grid of step u (within a
// small tolerance, as some fonts round their points), and the grid's offset.
func fit(vs []int, u int) (float64, int) {
	tol := u / 50
	count := map[int]int{}
	for _, v := range vs {
		count[((v%u)+u)%u]++
	}
	rem, n := 0, 0
	for r := range count {
		c := 0
		for r2, k := range count {
			if d := abs(r - r2); d <= tol || u-d <= tol {
				c += k
			}
		}
		if c > n || (c == n && r < rem) {
			rem, n = r, c
		}
	}
	return float64(n) / float64(len(vs)), rem
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
