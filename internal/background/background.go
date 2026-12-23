// Package background renders scalable, atmospheric terminal backgrounds
// (World map, Mountains, Waves, Topography, Starfield, Dot grid).
// Every pattern is cached by (style, width, height) so steady-state ticks are
// free, and always rendered at full terminal dimensions so toggling Zen mode
// never stretches or shifts the backdrop.
package background

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Kind identifies a background style.
type Kind struct {
	Name  string // saved in config.toml
	Label string // shown in Customize
}

// All lists every supported background in Customize order.
var All = []Kind{
	{Name: "none", Label: "Off"},
	{Name: "world-map", Label: "World map"},
	{Name: "mountains", Label: "Mountains"},
	{Name: "waves", Label: "Waves"},
	{Name: "topography", Label: "Topography"},
	{Name: "starfield", Label: "Starfield"},
	{Name: "grid", Label: "Dot grid"},
}

// Names returns all valid config names.
func Names() []string {
	out := make([]string, len(All))
	for i, k := range All {
		out[i] = k.Name
	}
	return out
}

// LabelOf returns the display label for name.
func LabelOf(name string) string {
	for _, k := range All {
		if k.Name == name {
			return k.Label
		}
	}
	return "Off"
}

// Braille dot bitmask for sub-pixel (dx in 0..1, dy in 0..3).
var brailleBit = [4][2]rune{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

type cacheKey struct {
	name string
	w, h int
}

var (
	cacheMu sync.Mutex
	cache   = map[cacheKey][]string{}
)

// Options controls colour and brightness of the rendered background.
type Options struct {
	Name        string // e.g. "world-map", "mountains", ...
	Color       string // "#RRGGBB", "ansi:N", or "" (terminal dim)
	CustomColor bool   // true if user explicitly set a background colour; false = dimmer clock colour
	ThemeBG     string // "#RRGGBB" or "" on System theme
	DarkBG      bool   // terminal darkness hint when ThemeBG == ""
}

// Render returns w×h styled lines for the full terminal canvas.
// Callers in non-zen mode slice lines[topH : topH+bodyH] so toggling Zen mode
// never stretches the background.
func Render(w, h int, opt Options) []string {
	if w <= 0 || h <= 0 || opt.Name == "" || opt.Name == "none" {
		return nil
	}
	raw := plainLines(opt.Name, w, h)
	if len(raw) == 0 {
		return nil
	}
	esc := styleEscape(opt)
	out := make([]string, len(raw))
	for i, line := range raw {
		if strings.TrimSpace(line) == "" {
			out[i] = line
			continue
		}
		var b strings.Builder
		b.Grow(len(line) + 32)
		inInk := false
		for _, r := range line {
			if r == ' ' {
				if inInk {
					b.WriteString("\x1b[0m")
					inInk = false
				}
				b.WriteByte(' ')
			} else {
				if !inInk {
					b.WriteString(esc)
					inInk = true
				}
				b.WriteRune(r)
			}
		}
		if inInk {
			b.WriteString("\x1b[0m")
		}
		out[i] = b.String()
	}
	return out
}

func plainLines(name string, w, h int) []string {
	key := cacheKey{name, w, h}
	cacheMu.Lock()
	if cached, ok := cache[key]; ok {
		cacheMu.Unlock()
		return cached
	}
	cacheMu.Unlock()

	var lines []string
	switch name {
	case "world-map":
		lines = renderWorldMap(w, h)
	case "mountains":
		lines = renderMountains(w, h)
	case "waves":
		lines = renderWaves(w, h)
	case "topography":
		lines = renderTopography(w, h)
	case "starfield":
		lines = renderStarfield(w, h)
	case "grid":
		lines = renderGrid(w, h)
	default:
		return nil
	}

	cacheMu.Lock()
	if len(cache) > 48 {
		cache = map[cacheKey][]string{}
	}
	cache[key] = lines
	cacheMu.Unlock()
	return lines
}

// styleEscape builds a calm, dimmed foreground escape sequence.
// When CustomColor is false (default clock colour), it blends more softly
// toward the background so the bright clock digits stay effortlessly readable.
func styleEscape(opt Options) string {
	alpha := 0.24
	if opt.CustomColor {
		alpha = 0.38
	}
	if rest, ok := strings.CutPrefix(opt.Color, "ansi:"); ok {
		if n, err := strconv.Atoi(rest); err == nil && n >= 0 && n <= 15 {
			// Map bright ANSI (9..15) down to normal (1..7) when using default
			// clock colour so bright themes don't wash out the clock.
			if !opt.CustomColor && n >= 9 {
				n -= 8
			}
			if n < 8 {
				return "\x1b[2;" + strconv.Itoa(30+n) + "m"
			}
			return "\x1b[2;" + strconv.Itoa(90+n-8) + "m"
		}
	}
	if r, g, b, ok := parseHex(opt.Color); ok {
		br, bg, bb, okBG := parseHex(opt.ThemeBG)
		if !okBG {
			if opt.DarkBG {
				br, bg, bb = 16, 16, 22
			} else {
				br, bg, bb = 240, 240, 244
			}
		}
		mr := int(float64(r)*alpha + float64(br)*(1-alpha) + 0.5)
		mg := int(float64(g)*alpha + float64(bg)*(1-alpha) + 0.5)
		mb := int(float64(b)*alpha + float64(bb)*(1-alpha) + 0.5)
		if !okBG {
			// Include SGR faint as an extra hint on System theme.
			return "\x1b[2;38;2;" + strconv.Itoa(mr) + ";" + strconv.Itoa(mg) + ";" + strconv.Itoa(mb) + "m"
		}
		return "\x1b[38;2;" + strconv.Itoa(mr) + ";" + strconv.Itoa(mg) + ";" + strconv.Itoa(mb) + "m"
	}
	return "\x1b[2m"
}

func parseHex(s string) (int, int, int, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF), true
}

func gridToBraille(grid []bool, w, h int) []string {
	pxW := w * 2
	lines := make([]string, h)
	for cy := 0; cy < h; cy++ {
		var b strings.Builder
		b.Grow(w * 3)
		for cx := 0; cx < w; cx++ {
			var bits rune
			for dy := 0; dy < 4; dy++ {
				rowOff := (cy*4 + dy) * pxW
				for dx := 0; dx < 2; dx++ {
					if grid[rowOff+cx*2+dx] {
						bits |= brailleBit[dy][dx]
					}
				}
			}
			if bits == 0 {
				b.WriteByte(' ')
			} else {
				b.WriteRune(0x2800 | bits)
			}
		}
		lines[cy] = b.String()
	}
	return lines
}

// --- 1. World Map ------------------------------------------------------------

type pt struct{ lon, lat float64 }

const (
	minLon = -170.0
	maxLon = 180.0
	minLat = -58.0
	maxLat = 78.0
)

var landmasses = [][]pt{
	// North America & Central America
	{
		{-166, 65}, {-162, 70}, {-150, 71}, {-135, 69}, {-122, 70}, {-110, 68},
		{-95, 69}, {-85, 66}, {-94, 60}, {-88, 56}, {-79, 52}, {-78, 58},
		{-73, 62}, {-64, 60}, {-56, 52}, {-60, 46}, {-66, 44}, {-70, 42},
		{-75, 38}, {-76, 35}, {-81, 31}, {-80, 25}, {-82, 26}, {-83, 30},
		{-89, 30}, {-95, 29}, {-97, 26}, {-97, 21}, {-91, 18}, {-87, 21},
		{-88, 16}, {-83, 15}, {-83, 10}, {-79, 9}, {-77, 8}, {-80, 7},
		{-84, 9}, {-88, 13}, {-93, 15}, {-100, 17}, {-105, 20}, {-109, 25},
		{-113, 31}, {-111, 24}, {-114, 28}, {-117, 32}, {-121, 35}, {-124, 41},
		{-124, 48}, {-130, 54}, {-139, 59}, {-150, 61}, {-158, 56}, {-163, 55},
		{-162, 60}, {-166, 62},
	},
	// Baffin & Arctic islands
	{{-84, 72}, {-72, 72}, {-62, 66}, {-66, 62}, {-74, 64}, {-82, 68}},
	{{-118, 73}, {-105, 73}, {-102, 69}, {-116, 69}},
	{{-96, 77}, {-78, 80}, {-74, 75}, {-90, 74}},
	// Greenland
	{
		{-72, 77}, {-52, 82}, {-22, 82}, {-16, 76}, {-22, 70}, {-35, 66},
		{-44, 60}, {-52, 64}, {-54, 70}, {-62, 75},
	},
	// Cuba & Hispaniola
	{{-85, 22}, {-79, 23}, {-74, 20}, {-78, 20}, {-83, 21}},
	{{-74, 20}, {-68, 19}, {-69, 18}, {-74, 18}},
	// South America
	{
		{-78, 9}, {-74, 11}, {-68, 11}, {-61, 10}, {-54, 6}, {-49, 0},
		{-42, -3}, {-35, -6}, {-35, -10}, {-39, -15}, {-41, -22}, {-48, -26},
		{-53, -33}, {-58, -38}, {-65, -42}, {-66, -48}, {-68, -55}, {-73, -54},
		{-75, -46}, {-72, -36}, {-71, -24}, {-71, -18}, {-77, -12}, {-81, -5},
		{-80, 1}, {-78, 5},
	},
	// Iceland, Great Britain & Ireland
	{{-24, 66}, {-14, 66}, {-14, 63}, {-23, 64}},
	{{-6, 58}, {-2, 58}, {1, 53}, {1, 51}, {-5, 50}, {-4, 54}},
	{{-10, 54}, {-6, 55}, {-6, 52}, {-10, 52}},
	// Eurasia
	{
		{-9, 37}, {-9, 43}, {-2, 43}, {-4, 48}, {2, 51}, {6, 53}, {9, 55},
		{11, 58}, {5, 61}, {10, 64}, {17, 69}, {28, 71}, {32, 69}, {40, 67},
		{46, 67}, {60, 69}, {72, 72}, {88, 74}, {106, 77}, {122, 73},
		{142, 72}, {162, 70}, {178, 67}, {170, 62},
		{162, 57}, {157, 51}, {155, 58}, {142, 59}, {136, 54}, {141, 49},
		{135, 43}, {130, 41},
		{129, 35}, {126, 35}, {125, 39}, {120, 40}, {122, 37}, {120, 34},
		{122, 30}, {119, 25}, {114, 22}, {108, 21},
		{109, 12}, {105, 9}, {102, 13}, {100, 13}, {103, 2}, {100, 5},
		{98, 12}, {95, 16}, {92, 22},
		{88, 22}, {85, 19}, {80, 13}, {77, 8}, {73, 15}, {72, 22}, {67, 25},
		{60, 25}, {56, 26}, {50, 29}, {52, 24}, {59, 22}, {53, 16}, {44, 13},
		{41, 18}, {35, 29},
		{36, 36}, {27, 37}, {26, 40}, {23, 38}, {20, 40}, {14, 45},
		{18, 41}, {15, 38}, {12, 42}, {8, 44}, {3, 43}, {-1, 37}, {-6, 36},
	},
	// Africa
	{
		{-6, 36}, {3, 37}, {11, 37}, {12, 33}, {20, 32}, {25, 32}, {33, 31},
		{35, 27}, {40, 18}, {43, 12}, {51, 12}, {48, 5}, {41, -2}, {40, -11},
		{35, -20}, {32, -26}, {28, -33}, {20, -35}, {17, -30}, {14, -22},
		{12, -13}, {12, -6}, {9, 0}, {9, 4}, {3, 6}, {-4, 5}, {-8, 5},
		{-13, 9}, {-17, 15}, {-16, 21}, {-13, 28}, {-9, 32},
	},
	// Madagascar, Sri Lanka, Japan, Taiwan, Philippines, Indonesia, New Guinea, Australia, NZ
	{{49, -12}, {50, -16}, {47, -25}, {44, -25}, {44, -18}, {47, -14}},
	{{80, 9}, {82, 7}, {80, 6}, {79, 8}},
	{{141, 45}, {145, 43}, {141, 41}, {140, 43}},
	{{140, 41}, {141, 36}, {136, 34}, {130, 33}, {131, 31}, {133, 35}, {138, 37}},
	{{121, 25}, {122, 23}, {120, 22}, {120, 24}},
	{{120, 18}, {123, 16}, {124, 12}, {126, 7}, {123, 7}, {121, 13}},
	{{95, 5}, {99, 3}, {105, -5}, {103, -6}, {98, 0}},
	{{106, -6}, {114, -8}, {113, -9}, {106, -7}},
	{{115, 6}, {119, 4}, {117, -3}, {111, -3}, {109, 1}, {113, 4}},
	{{119, 1}, {125, 1}, {122, -5}, {119, -4}},
	{{132, -1}, {141, -3}, {150, -10}, {147, -10}, {140, -8}, {134, -4}},
	{
		{114, -22}, {122, -18}, {130, -12}, {136, -12}, {137, -16}, {141, -16},
		{142, -11}, {146, -18}, {153, -27}, {150, -37}, {144, -38}, {138, -35},
		{131, -32}, {122, -34}, {115, -34}, {113, -27},
	},
	{{145, -41}, {148, -41}, {147, -43}, {145, -43}},
	{{173, -35}, {178, -38}, {176, -41}, {174, -40}},
	{{171, -41}, {174, -42}, {169, -46}, {167, -45}},
}

func renderWorldMap(w, h int) []string {
	pxW, pxH := w*2, h*4
	grid := make([]bool, pxW*pxH)

	// Fit the map to a natural cartographic aspect ratio (~2.35:1 in square
	// Braille sub-pixels) and center it so continents never look vertically
	// stretched on standard terminals or squashed on ultrawides.
	const mapAspect = 2.35
	availW := float64(max(1, pxW-1))
	availH := float64(max(1, pxH-1))
	drawW := availW
	drawH := drawW / mapAspect
	if drawH > availH {
		drawH = availH
		drawW = drawH * mapAspect
	}
	offX := (availW - drawW) / 2
	offY := (availH - drawH) / 2

	for _, poly := range landmasses {
		n := len(poly)
		if n < 3 {
			continue
		}
		px := make([]float64, n)
		py := make([]float64, n)
		minY, maxY := pxH-1, 0
		for i, p := range poly {
			px[i] = offX + (p.lon-minLon)/(maxLon-minLon)*drawW
			py[i] = offY + (maxLat-p.lat)/(maxLat-minLat)*drawH
			iy := int(py[i])
			if iy < minY {
				minY = iy
			}
			if iy > maxY {
				maxY = iy
			}
		}
		minY = max(0, minY)
		maxY = min(pxH-1, maxY)
		var xs []float64
		for y := minY; y <= maxY; y++ {
			fy := float64(y) + 0.5
			xs = xs[:0]
			for i := 0; i < n; i++ {
				j := (i + 1) % n
				y0, y1 := py[i], py[j]
				if (y0 <= fy && y1 > fy) || (y1 <= fy && y0 > fy) {
					t := (fy - y0) / (y1 - y0)
					xs = append(xs, px[i]+t*(px[j]-px[i]))
				}
			}
			sort.Float64s(xs)
			for i := 0; i+1 < len(xs); i += 2 {
				x0 := max(0, int(xs[i]+0.5))
				x1 := min(pxW-1, int(xs[i+1]+0.5))
				rowOff := y * pxW
				for x := x0; x <= x1; x++ {
					grid[rowOff+x] = true
				}
			}
		}
	}
	return gridToBraille(grid, w, h)
}

// --- 2. Mountains ------------------------------------------------------------

// renderMountains draws three layered alpine ridges along the lower half with
// subtle stars scattered across the upper sky.
func renderMountains(w, h int) []string {
	pxW, pxH := w*2, h*4
	grid := make([]bool, pxW*pxH)

	ridge := func(t float64, base, amp, f1, f2, f3, p1, p2, p3 float64) float64 {
		// Triangular-ish ridge profile using abs(sin) blended with harmonics.
		v := 0.55*(1-math.Abs(math.Sin(t*f1+p1))) +
			0.30*(1-math.Abs(math.Sin(t*f2+p2))) +
			0.15*math.Sin(t*f3+p3)
		return base - amp*v
	}

	for x := 0; x < pxW; x++ {
		t := float64(x) / float64(max(1, pxW-1))
		// Far ridge (outline + sparse stipple), mid ridge (dithered fill), near ridge (solid fill)
		yFar := int(ridge(t, 0.66, 0.34, 4.2, 11.0, 23.0, 0.4, 1.2, 2.5) * float64(pxH))
		yMid := int(ridge(t, 0.78, 0.28, 3.1, 8.7, 19.0, 2.1, 0.3, 1.1) * float64(pxH))
		yNear := int(ridge(t, 0.90, 0.22, 2.5, 6.9, 15.0, 4.0, 2.4, 0.7) * float64(pxH))

		for y := max(0, yFar); y < pxH; y++ {
			switch {
			case y >= yNear:
				grid[y*pxW+x] = true
			case y >= yMid:
				// Crisp contour + 50% checkerboard shade
				if y <= yMid+1 || (x+y)%2 == 0 {
					grid[y*pxW+x] = true
				}
			case y >= yFar:
				// Subtle distant ridge outline + light snow stipple
				if y <= yFar+1 || (x%3 == 0 && y%3 == 0) {
					grid[y*pxW+x] = true
				}
			}
		}
	}

	// Sparse stars in the open sky above the tallest ridge
	for cy := 0; cy < h/2; cy++ {
		for cx := 0; cx < w; cx++ {
			if hash2D(cx, cy, 91)%43 == 0 {
				px := cx*2 + int(hash2D(cx, cy, 7)%2)
				py := cy*4 + int(hash2D(cx, cy, 13)%4)
				if py < pxH && px < pxW && !grid[py*pxW+px] {
					grid[py*pxW+px] = true
				}
			}
		}
	}
	return gridToBraille(grid, w, h)
}

// --- 3. Waves ----------------------------------------------------------------

// renderWaves draws calm, flowing Braille sine ribbons across the canvas.
func renderWaves(w, h int) []string {
	pxW, pxH := w*2, h*4
	grid := make([]bool, pxW*pxH)

	numWaves := max(5, h/3)
	for i := 0; i < numWaves; i++ {
		frac := (float64(i) + 0.5) / float64(numWaves)
		centerY := frac * float64(pxH)
		amp := float64(pxH) * (0.045 + 0.025*math.Sin(float64(i)*1.3))
		freq := 2.0 * math.Pi * (1.4 + 0.25*math.Mod(float64(i), 3)) / float64(max(1, pxW))
		phase := float64(i) * 0.85
		for x := 0; x < pxW; x++ {
			fx := float64(x)
			y := centerY + amp*math.Sin(fx*freq+phase) + (amp*0.35)*math.Cos(fx*freq*2.1-phase*0.6)
			iy := int(math.Round(y))
			if iy >= 0 && iy < pxH {
				grid[iy*pxW+x] = true
			}
		}
	}
	return gridToBraille(grid, w, h)
}

// --- 4. Topography -----------------------------------------------------------

// renderTopography draws smooth procedural elevation contour lines in Braille.
func renderTopography(w, h int) []string {
	pxW, pxH := w*2, h*4
	grid := make([]bool, pxW*pxH)

	// Smooth sum of harmonics creates organic island/valley topography.
	elev := func(x, y int) float64 {
		nx := float64(x) / float64(max(1, pxW)) * 6.2
		ny := float64(y) / float64(max(1, pxH)) * 4.4
		v := math.Sin(nx*1.1+0.4)*math.Cos(ny*1.2-0.3) +
			0.55*math.Sin(nx*2.1-ny*1.7+1.2) +
			0.35*math.Cos(nx*1.6+ny*2.4-0.8) +
			0.20*math.Sin(nx*3.5+ny*2.9+2.1)
		return v
	}

	const levels = 7.0
	bands := make([]int, pxW*pxH)
	for y := 0; y < pxH; y++ {
		for x := 0; x < pxW; x++ {
			bands[y*pxW+x] = int(math.Floor((elev(x, y) + 2.2) * levels / 4.4))
		}
	}
	// Mark isoline transitions between adjacent elevation bands.
	for y := 0; y < pxH-1; y++ {
		row := y * pxW
		next := (y + 1) * pxW
		for x := 0; x < pxW-1; x++ {
			b := bands[row+x]
			if b != bands[row+x+1] || b != bands[next+x] {
				grid[row+x] = true
			}
		}
	}
	return gridToBraille(grid, w, h)
}

// --- 5. Starfield ------------------------------------------------------------

// renderStarfield draws a calm, deterministic night sky with varied star glyphs.
func renderStarfield(w, h int) []string {
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		var b strings.Builder
		b.Grow(w * 2)
		for x := 0; x < w; x++ {
			hv := hash2D(x, y, 1337)
			switch {
			case hv%197 == 0:
				b.WriteRune('✦')
			case hv%131 == 0:
				b.WriteRune('✧')
			case hv%73 == 0:
				b.WriteRune('∘')
			case hv%41 == 0:
				b.WriteRune('·')
			case hv%53 == 0:
				b.WriteRune('˙')
			default:
				b.WriteByte(' ')
			}
		}
		lines[y] = b.String()
	}
	return lines
}

// --- 6. Dot grid -------------------------------------------------------------

// renderGrid draws a Swiss architectural micro-dot matrix with subtle
// intersection crosshairs.
func renderGrid(w, h int) []string {
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		var b strings.Builder
		b.Grow(w * 2)
		for x := 0; x < w; x++ {
			switch {
			case x%12 == 0 && y%6 == 0:
				b.WriteRune('┼')
			case x%4 == 0 && y%2 == 0:
				b.WriteRune('·')
			default:
				b.WriteByte(' ')
			}
		}
		lines[y] = b.String()
	}
	return lines
}

func hash2D(x, y, seed int) uint32 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(seed)*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	return h ^ (h >> 16)
}
