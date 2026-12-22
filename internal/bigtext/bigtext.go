// Package bigtext draws big pixel-font text for the clock and timers.
//
// Fonts come from github.com/paulilaaso/bit/ansifonts. We take the raw glyph
// bitmaps and compose them ourselves so that every digit has the same width
// (the clock never shifts sideways when a digit changes), and we apply the
// colour, gradient and shadow across the whole joined block so gradients stay
// smooth and stable.
package bigtext

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/paulilaaso/bit/ansifonts"
)

// Options controls how text looks.
type Options struct {
	Font          string
	Color         string // #RRGGBB
	Gradient      bool
	GradientColor string
	Direction     string // left-right | right-left | up-down | down-up
	Shadow        bool
	ShadowX       int
	ShadowY       int
	ShadowStyle   string // light | medium | dark
	Scale         float64
	Spacing       int
}

// Result is rendered text.
type Result struct {
	Lines []string
	W, H  int
	// Spans gives, per rune of the input, its [start,end) columns in Lines.
	Spans [][2]int
	// Plain is true when the text did not fit even at the smallest size and
	// was drawn as normal text.
	Plain bool
	Scale float64
}

// charset is what a face supports.
const charset = "0123456789: "

var (
	mu       sync.Mutex
	fonts    = map[string]*ansifonts.Font{}
	faces    = map[faceKey]*face{}
	usable   []string
	usableOK bool
	cache    = map[string]Result{}
)

type faceKey struct {
	font  string
	scale float64
}

type face struct {
	glyphs map[rune][]string // every glyph has the same number of rows
	h      int
	half   bool // uses half blocks (▀▄); shadows are then turned off, like bit does
}

func loadFont(name string) (*ansifonts.Font, error) {
	if f, ok := fonts[name]; ok {
		return f, nil
	}
	loadCustomFonts()
	if f, ok := customFonts[name]; ok {
		return f, nil
	}
	f, err := ansifonts.LoadFont(name)
	if err != nil {
		return nil, err
	}
	fonts[name] = f
	return f, nil
}

// supports reports whether a font has all digits and ':'.
func supports(f *ansifonts.Font) bool {
	for _, r := range "0123456789:" {
		g, ok := f.FontData.Characters[string(r)]
		if !ok || len(g) == 0 {
			return false
		}
		ink := false
		for _, row := range g {
			if strings.ContainsAny(row, "█▀▄") {
				ink = true
			}
		}
		if !ink {
			return false
		}
	}
	return true
}

// ListFonts returns the sorted names of built-in fonts that can draw a
// clock, followed by the custom fonts (see IsCustom).
func ListFonts() []string {
	mu.Lock()
	defer mu.Unlock()
	if usableOK {
		return usable
	}
	names, err := ansifonts.ListFonts()
	if err == nil {
		for _, n := range names {
			f, err := loadFont(n)
			if err == nil && supports(f) {
				usable = append(usable, n)
			}
		}
	}
	sort.Strings(usable)
	loadCustomFonts()
	for _, n := range customNames {
		if !slices.Contains(usable, n) {
			usable = append(usable, n)
		}
	}
	usableOK = true
	return usable
}

// Has reports whether name is a usable font.
func Has(name string) bool {
	for _, n := range ListFonts() {
		if n == name {
			return true
		}
	}
	return false
}

// FontInfo returns author and licence of a font.
func FontInfo(name string) (author, license string) {
	mu.Lock()
	defer mu.Unlock()
	f, err := loadFont(name)
	if err != nil {
		return "", ""
	}
	return f.FontData.Author, f.FontData.License
}

// --- pixels -------------------------------------------------------------

// toPixels turns block rows into a pixel grid: each cell is 1 pixel wide and
// 2 pixels tall (█ both, ▀ top, ▄ bottom). Anything else is empty, which also
// drops any unexpected control characters in font data.
func toPixels(rows []string) [][]bool {
	w := 0
	rr := make([][]rune, len(rows))
	for i, r := range rows {
		rr[i] = []rune(r)
		w = max(w, len(rr[i]))
	}
	px := make([][]bool, len(rows)*2)
	for i := range px {
		px[i] = make([]bool, w)
	}
	for y, row := range rr {
		for x, c := range row {
			switch c {
			case '█':
				px[2*y][x], px[2*y+1][x] = true, true
			case '▀':
				px[2*y][x] = true
			case '▄':
				px[2*y+1][x] = true
			}
		}
	}
	return px
}

func fromPixels(px [][]bool) []string {
	if len(px)%2 == 1 {
		px = append(px, make([]bool, len(px[0])))
	}
	out := make([]string, 0, len(px)/2)
	for y := 0; y < len(px); y += 2 {
		var b strings.Builder
		for x := range px[y] {
			t, u := px[y][x], px[y+1][x]
			switch {
			case t && u:
				b.WriteRune('█')
			case t:
				b.WriteRune('▀')
			case u:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		out = append(out, b.String())
	}
	return out
}

func scalePixels(px [][]bool, s float64) [][]bool {
	if len(px) == 0 || s == 1 {
		return px
	}
	h, w := len(px), len(px[0])
	if s < 1 {
		// halve: a pixel is on if any pixel of its 2×2 source is on, so thin
		// strokes survive.
		nh, nw := (h+1)/2, (w+1)/2
		out := make([][]bool, nh)
		for y := range out {
			out[y] = make([]bool, nw)
			for x := range out[y] {
				for dy := 0; dy < 2; dy++ {
					for dx := 0; dx < 2; dx++ {
						sy, sx := 2*y+dy, 2*x+dx
						if sy < h && sx < w && px[sy][sx] {
							out[y][x] = true
						}
					}
				}
			}
		}
		return out
	}
	k := int(s)
	out := make([][]bool, h*k)
	for y := range out {
		out[y] = make([]bool, w*k)
		for x := range out[y] {
			out[y][x] = px[y/k][x/k]
		}
	}
	return out
}

// --- faces ----------------------------------------------------------------

func inkBounds(rows []string) (lo, hi int) {
	lo, hi = -1, -1
	for _, r := range rows {
		for i, c := range []rune(r) {
			if c != ' ' {
				if lo < 0 || i < lo {
					lo = i
				}
				if i+1 > hi {
					hi = i + 1
				}
			}
		}
	}
	return
}

func cut(row string, lo, hi int) string {
	r := []rune(row)
	for len(r) < hi {
		r = append(r, ' ')
	}
	return string(r[lo:hi])
}

func getFace(name string, scale float64) (*face, error) {
	key := faceKey{name, scale}
	if f, ok := faces[key]; ok {
		return f, nil
	}
	font, err := loadFont(name)
	if err != nil {
		return nil, err
	}
	if !supports(font) {
		return nil, fmt.Errorf("font %q has no clock digits", name)
	}
	raw := map[rune][]string{}
	for _, r := range "0123456789:" {
		raw[r] = fromPixels(scalePixels(toPixels(font.FontData.Characters[string(r)]), scale))
	}
	// widest digit decides the digit cell width
	digitW := 0
	for _, r := range "0123456789" {
		lo, hi := inkBounds(raw[r])
		digitW = max(digitW, hi-lo)
	}
	maxRows := 0
	for _, g := range raw {
		maxRows = max(maxRows, len(g))
	}
	f := &face{glyphs: map[rune][]string{}}
	for r, g := range raw {
		lo, hi := inkBounds(g)
		if lo < 0 {
			lo, hi = 0, 1
		}
		w := hi - lo
		cellW, padL := w, 0
		if r >= '0' && r <= '9' {
			cellW = digitW
			padL = (digitW - w) / 2
		}
		off := (maxRows - len(g)) / 2
		rows := make([]string, maxRows)
		for y := range rows {
			s := strings.Repeat(" ", cellW)
			if gy := y - off; gy >= 0 && gy < len(g) {
				s = strings.Repeat(" ", padL) + cut(g[gy], lo, hi) + strings.Repeat(" ", cellW-padL-w)
			}
			rows[y] = s
			if strings.ContainsAny(s, "▀▄") {
				f.half = true
			}
		}
		f.glyphs[r] = rows
	}
	f.glyphs[' '] = blankRows(maxRows, max(1, digitW/2))
	// drop rows that are empty in every glyph (stable height across seconds)
	top, bot := 0, maxRows
	blank := func(y int) bool {
		for _, g := range f.glyphs {
			if strings.TrimSpace(g[y]) != "" {
				return false
			}
		}
		return true
	}
	for top < bot && blank(top) {
		top++
	}
	for bot > top && blank(bot-1) {
		bot--
	}
	for r, g := range f.glyphs {
		f.glyphs[r] = g[top:bot]
	}
	f.h = bot - top
	faces[key] = f
	return f, nil
}

func blankRows(h, w int) []string {
	rows := make([]string, h)
	for i := range rows {
		rows[i] = strings.Repeat(" ", w)
	}
	return rows
}

// --- render ------------------------------------------------------------------

// Render draws text at o.Scale.
func Render(text string, o Options) (Result, error) {
	mu.Lock()
	defer mu.Unlock()
	return render(text, o)
}

func render(text string, o Options) (Result, error) {
	if o.Scale == 0 {
		o.Scale = 1
	}
	key := "r|" + text + "|" + fmt.Sprintf("%+v", o)
	if r, ok := cache[key]; ok {
		return r, nil
	}
	f, err := getFace(o.Font, o.Scale)
	if err != nil {
		return Result{}, err
	}
	runes := []rune(text)
	// compose plain block
	rows := make([][]rune, f.h)
	spans := make([][2]int, len(runes))
	x := 0
	for i, r := range runes {
		g, ok := f.glyphs[r]
		if !ok {
			g = f.glyphs[' ']
		}
		if i > 0 {
			for y := range rows {
				for k := 0; k < o.Spacing; k++ {
					rows[y] = append(rows[y], ' ')
				}
			}
			x += o.Spacing
		}
		gw := 0
		for y := range rows {
			gr := []rune(g[y])
			gw = len(gr)
			rows[y] = append(rows[y], gr...)
		}
		spans[i] = [2]int{x, x + gw}
		x += gw
	}
	res := colorize(rows, spans, f.half, o)
	res.Scale = o.Scale
	if len(cache) > 512 {
		cache = map[string]Result{}
	}
	cache[key] = res
	return res, nil
}

var shadeChars = map[string]rune{"light": '░', "medium": '▒', "dark": '▓'}

type cell struct {
	r      rune
	main   bool
	srcRow int
}

func colorize(plain [][]rune, spans [][2]int, half bool, o Options) Result {
	h := len(plain)
	w := 0
	for _, r := range plain {
		w = max(w, len(r))
	}
	sx, sy := 0, 0
	if o.Shadow && !half {
		sx, sy = o.ShadowX, o.ShadowY
	}
	minX, maxX := min(0, sx), w+max(0, sx)
	minY, maxY := min(0, sy), h+max(0, sy)
	cw, ch := maxX-minX, maxY-minY
	canvas := make([][]cell, ch)
	for i := range canvas {
		canvas[i] = make([]cell, cw)
		for j := range canvas[i] {
			canvas[i][j].r = ' '
		}
	}
	shade := shadeChars[o.ShadowStyle]
	if shade == 0 {
		shade = '▒'
	}
	if o.Shadow && !half {
		for y, row := range plain {
			for x, c := range row {
				if c != ' ' {
					canvas[y+sy-minY][x+sx-minX] = cell{shade, false, y}
				}
			}
		}
	}
	for y, row := range plain {
		for x, c := range row {
			if c != ' ' {
				canvas[y-minY][x-minX] = cell{c, true, y}
			}
		}
	}
	r0, g0, b0 := hexRGB(o.Color)
	r1, g1, b1 := hexRGB(o.GradientColor)
	grad := o.Gradient && !strings.EqualFold(o.Color, o.GradientColor) && isHex(o.Color) && isHex(o.GradientColor)
	fixed := fgEsc(o.Color, "")
	lines := make([]string, ch)
	for y := range canvas {
		var b strings.Builder
		last := ""
		for x, c := range canvas[y] {
			if c.r == ' ' {
				if last != "" {
					b.WriteString("\x1b[0m")
					last = ""
				}
				b.WriteByte(' ')
				continue
			}
			var fct float64
			if grad {
				switch o.Direction {
				case "up-down", "down-up":
					if h > 1 {
						fct = float64(c.srcRow) / float64(h-1)
					}
					if o.Direction == "down-up" {
						fct = 1 - fct
					}
				default:
					if cw > 1 {
						fct = float64(x) / float64(cw-1)
					}
					if o.Direction == "right-left" {
						fct = 1 - fct
					}
				}
			}
			cr := lerp(r0, r1, fct)
			cg := lerp(g0, g1, fct)
			cb := lerp(b0, b1, fct)
			if !c.main && !grad {
				cr, cg, cb = r0, g0, b0
			}
			esc := fixed
			if grad {
				esc = "\x1b[38;2;" + strconv.Itoa(cr) + ";" + strconv.Itoa(cg) + ";" + strconv.Itoa(cb) + "m"
			}
			if esc != last {
				b.WriteString(esc)
				last = esc
			}
			b.WriteRune(c.r)
		}
		if last != "" {
			b.WriteString("\x1b[0m")
		}
		lines[y] = b.String()
	}
	out := make([][2]int, len(spans))
	for i, s := range spans {
		out[i] = [2]int{s[0] - minX, s[1] - minX}
	}
	return Result{Lines: lines, W: cw, H: ch, Spans: out}
}

func lerp(a, b int, f float64) int {
	v := int(float64(a) + f*float64(b-a) + 0.5)
	return max(0, min(255, v))
}

func isHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// fgEsc returns the escape code for a colour string: "#RRGGBB" (truecolor),
// "ansi:N" (one of the terminal's 16 colours) or "" (terminal default).
// extra (e.g. "1" for bold) is put in front.
func fgEsc(s, extra string) string {
	pre := "\x1b["
	if extra != "" {
		pre += extra + ";"
	}
	if rest, ok := strings.CutPrefix(s, "ansi:"); ok {
		if n, err := strconv.Atoi(rest); err == nil && n >= 0 && n <= 15 {
			if n < 8 {
				return pre + strconv.Itoa(30+n) + "m"
			}
			return pre + strconv.Itoa(90+n-8) + "m"
		}
	}
	if !isHex(s) {
		return pre + "39m"
	}
	r, g, b := hexRGB(s)
	return pre + "38;2;" + strconv.Itoa(r) + ";" + strconv.Itoa(g) + ";" + strconv.Itoa(b) + "m"
}

func hexRGB(s string) (int, int, int) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return 255, 255, 255
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 255, 255, 255
	}
	return int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF)
}

// Fit draws text as large as possible up to o.Scale inside maxW×maxH:
// it steps the scale down (4 → 2 → 1 → 0.5) and finally falls back to plain
// text. It never wraps or clips a glyph.
func Fit(text string, o Options, maxW, maxH int) Result {
	mu.Lock()
	defer mu.Unlock()
	if o.Scale == 0 {
		o.Scale = 1
	}
	for _, s := range []float64{4, 2, 1, 0.5} {
		if s > o.Scale {
			continue
		}
		oo := o
		oo.Scale = s
		r, err := render(text, oo)
		if err != nil {
			break
		}
		if r.W <= maxW && r.H <= maxH {
			return r
		}
	}
	return plain(text, o)
}

// Plain renders text as one line in the main colour.
func plain(text string, o Options) Result {
	esc := fgEsc(o.Color, "1")
	spans := make([][2]int, 0, len(text))
	for i := range []rune(text) {
		spans = append(spans, [2]int{i, i + 1})
	}
	w := len([]rune(text))
	return Result{Lines: []string{esc + text + "\x1b[0m"}, W: w, H: 1, Spans: spans, Plain: true}
}
