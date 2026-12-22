// Package ui is a tiny layout kit: blocks of styled text that carry their
// clickable zones along, so mouse and keyboard always hit the same actions.
package ui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Zone is a clickable/focusable area.
type Zone struct {
	ID         string
	X, Y, W, H int
	// Focusable zones take part in the keyboard focus ring.
	Focusable bool
	Click     func() tea.Cmd
	Inc, Dec  func() tea.Cmd // mouse wheel up / down
}

// Contains reports whether the cell (x, y) is inside the zone.
func (z Zone) Contains(x, y int) bool {
	return x >= z.X && x < z.X+z.W && y >= z.Y && y < z.Y+z.H
}

// Block is a rectangle of styled lines plus its zones (relative to the block).
type Block struct {
	Lines []string
	W     int
	Zones []Zone
}

// H is the number of lines.
func (b Block) H() int { return len(b.Lines) }

// Width returns the display width of a styled string.
func Width(s string) int { return ansi.StringWidth(s) }

// Text makes a block from a (possibly multi-line) styled string.
func Text(s string) Block {
	lines := strings.Split(s, "\n")
	w := 0
	for _, l := range lines {
		w = max(w, Width(l))
	}
	return Block{Lines: lines, W: w}
}

// Empty is a blank block.
func Empty(w, h int) Block {
	lines := make([]string, h)
	return Block{Lines: lines, W: w}
}

// WithZone adds a zone covering the whole block.
func (b Block) WithZone(z Zone) Block {
	z.X, z.Y, z.W, z.H = 0, 0, b.W, b.H()
	b.Zones = append(append([]Zone(nil), b.Zones...), z)
	return b
}

func shift(zs []Zone, dx, dy int) []Zone {
	out := make([]Zone, len(zs))
	for i, z := range zs {
		z.X += dx
		z.Y += dy
		out[i] = z
	}
	return out
}

func padRight(s string, w int) string {
	if d := w - Width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

// Align is a horizontal or vertical position.
type Align int

const (
	Start Align = iota
	Center
	End
)

// AlignOf maps "left"/"center"/"right".
func AlignOf(s string) Align {
	switch s {
	case "left":
		return Start
	case "right":
		return End
	}
	return Center
}

func offset(free int, a Align) int {
	if free <= 0 {
		return 0
	}
	switch a {
	case Center:
		return free / 2
	case End:
		return free
	}
	return 0
}

// HJoin places blocks side by side with gap columns between them; shorter
// blocks are vertically centred.
func HJoin(gap int, bs ...Block) Block {
	var out Block
	h := 0
	for _, b := range bs {
		h = max(h, b.H())
	}
	out.Lines = make([]string, h)
	x := 0
	for i, b := range bs {
		if i > 0 && gap > 0 {
			for y := range out.Lines {
				out.Lines[y] += strings.Repeat(" ", gap)
			}
			x += gap
		}
		dy := (h - b.H()) / 2
		for y := range out.Lines {
			line := ""
			if by := y - dy; by >= 0 && by < b.H() {
				line = b.Lines[by]
			}
			out.Lines[y] += padRight(line, b.W)
		}
		out.Zones = append(out.Zones, shift(b.Zones, x, dy)...)
		x += b.W
	}
	out.W = x
	return out
}

// VJoin stacks blocks, aligning each horizontally inside the widest.
func VJoin(a Align, bs ...Block) Block {
	var out Block
	for _, b := range bs {
		out.W = max(out.W, b.W)
	}
	for _, b := range bs {
		dx := offset(out.W-b.W, a)
		y := len(out.Lines)
		for _, l := range b.Lines {
			out.Lines = append(out.Lines, strings.Repeat(" ", dx)+padRight(l, b.W)+strings.Repeat(" ", out.W-b.W-dx))
		}
		out.Zones = append(out.Zones, shift(b.Zones, dx, y)...)
	}
	return out
}

// Place puts b inside a w×h area. Content larger than the area is cut.
func Place(w, h int, ha, va Align, b Block) Block {
	dx, dy := offset(w-b.W, ha), offset(h-b.H(), va)
	out := Block{W: w, Lines: make([]string, h)}
	for y := range out.Lines {
		by := y - dy
		if by < 0 || by >= b.H() {
			out.Lines[y] = strings.Repeat(" ", w)
			continue
		}
		line := strings.Repeat(" ", dx) + padRight(b.Lines[by], b.W)
		if Width(line) > w {
			line = ansi.Truncate(line, w, "")
		}
		out.Lines[y] = padRight(line, w)
	}
	out.Zones = clip(shift(b.Zones, dx, dy), w, h)
	return out
}

// clip keeps the part of each zone inside a w×h area and drops zones that are
// fully outside, so hidden buttons cannot be clicked or focused.
func clip(zs []Zone, w, h int) []Zone {
	out := zs[:0:0]
	for _, z := range zs {
		x0, y0 := max(z.X, 0), max(z.Y, 0)
		x1, y1 := min(z.X+z.W, w), min(z.Y+z.H, h)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		// a button cut in half is still usable by the mouse, but keyboard
		// focus should only land on buttons that are fully visible
		if x0 != z.X || y0 != z.Y || x1 != z.X+z.W || y1 != z.Y+z.H {
			z.Focusable = false
		}
		z.X, z.Y, z.W, z.H = x0, y0, x1-x0, y1-y0
		out = append(out, z)
	}
	return out
}

// Flow lays blocks out left to right with gap columns between them, starting
// a new row (centred) when the next block would go past width w.
func Flow(w, gap int, bs ...Block) Block {
	var rows []Block
	var cur []Block
	curW := 0
	for _, b := range bs {
		add := b.W
		if len(cur) > 0 {
			add += gap
		}
		if len(cur) > 0 && curW+add > w {
			rows = append(rows, HJoin(gap, cur...))
			cur, curW = nil, 0
			add = b.W
		}
		cur = append(cur, b)
		curW += add
	}
	if len(cur) > 0 {
		rows = append(rows, HJoin(gap, cur...))
	}
	return VJoin(Center, rows...)
}

// String joins the lines.
func (b Block) String() string { return strings.Join(b.Lines, "\n") }

// Overlay draws top over base at (x, y). When modal is true, the background is
// gently dimmed (scrim) and its interactive zones are dropped so the modal owns
// all clicks and focus.
func Overlay(base, top Block, x, y int, modal bool) Block {
	return overlay(base, top, x, y, modal, modal)
}

// OverlayKeepColor draws a modal overlay (blocking clicks behind it) without
// stripping background colours — used by the theme picker so live theme changes
// remain visible behind the popup.
func OverlayKeepColor(base, top Block, x, y int) Block {
	return overlay(base, top, x, y, true, false)
}

func overlay(base, top Block, x, y int, dropBaseZones, scrim bool) Block {
	bgStr := base.String()
	if scrim {
		dimLines := make([]string, len(base.Lines))
		for i, l := range base.Lines {
			plain := ansi.Strip(l)
			dimLines[i] = "\x1b[2m" + plain + "\x1b[0m"
		}
		bgStr = strings.Join(dimLines, "\n")
	}
	c := lipgloss.NewCompositor(
		lipgloss.NewLayer(bgStr),
		lipgloss.NewLayer(top.String()).X(x).Y(y).Z(1),
	)
	out := Text(c.Render())
	// keep the base size
	for len(out.Lines) < base.H() {
		out.Lines = append(out.Lines, strings.Repeat(" ", base.W))
	}
	if len(out.Lines) > base.H() {
		out.Lines = out.Lines[:base.H()]
	}
	out.W = base.W
	if !dropBaseZones {
		out.Zones = append(out.Zones, base.Zones...)
	}
	out.Zones = append(out.Zones, shift(top.Zones, x, y)...)
	return out
}

type termCell struct {
	text        string
	sgr         string
	transparent bool
	cont        bool // second column of a 2-cell wide glyph
}

func sgrHasBackground(seq string) (setBG, clearBG, isReset bool) {
	// seq looks like "\x1b[...m"
	body := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
	if body == "" {
		return false, true, true
	}
	parts := strings.Split(body, ";")
	for i := 0; i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			continue
		}
		switch {
		case n == 0:
			isReset = true
			setBG, clearBG = false, true
		case n == 7 || (n >= 40 && n <= 47) || (n >= 100 && n <= 107):
			setBG, clearBG = true, false
		case n == 48:
			setBG, clearBG = true, false
			// skip 48;5;N or 48;2;R;G;B
			if i+1 < len(parts) {
				if parts[i+1] == "5" {
					i += 2
				} else if parts[i+1] == "2" {
					i += 4
				}
			}
		case n == 38:
			// foreground extended color — skip its args so "7" inside RGB isn't misread
			if i+1 < len(parts) {
				if parts[i+1] == "5" {
					i += 2
				} else if parts[i+1] == "2" {
					i += 4
				}
			}
		case n == 27 || n == 49:
			clearBG = true
			setBG = false
		}
	}
	return setBG, clearBG, isReset
}

func parseLineCells(line string, width int) []termCell {
	cells := make([]termCell, width)
	for i := range cells {
		cells[i] = termCell{text: " ", transparent: true}
	}
	col := 0
	sgr := ""
	hasBG := false
	for i := 0; i < len(line) && col < width; {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
				j++
			}
			if j < len(line) {
				seq := line[i : j+1]
				if line[j] == 'm' {
					setBG, clearBG, isReset := sgrHasBackground(seq)
					if isReset {
						sgr = ""
						hasBG = false
					}
					if setBG {
						hasBG = true
					} else if clearBG && !isReset {
						hasBG = false
					}
					if !isReset || setBG {
						sgr += seq
					}
				}
				i = j + 1
				continue
			}
		}
		// Decode a grapheme cluster (handles VS16 / combining marks / emoji).
		cluster, w := ansi.FirstGraphemeCluster(line[i:], ansi.GraphemeWidth)
		if cluster == "" {
			_, sz := utf8.DecodeRuneInString(line[i:])
			if sz <= 0 {
				break
			}
			i += sz
			continue
		}
		i += len(cluster)
		if w <= 0 {
			if col > 0 {
				cells[col-1].text += cluster
			}
			continue
		}
		trans := cluster == " " && !hasBG
		cells[col] = termCell{text: cluster, sgr: sgr, transparent: trans}
		if w == 2 && col+1 < width {
			cells[col+1] = termCell{cont: true, transparent: trans}
		}
		col += w
	}
	return cells
}

// CompositeOver draws fg on top of bg, letting bg show through wherever fg has
// plain unstyled spaces (no background color). When halo > 0, up to halo plain
// spaces on either side of any opaque fg cell are also kept clear so text,
// spaces between words, and digit interiors remain cleanly legible over the
// background. Preserves fg's zones and size.
func CompositeOver(bg, fg Block, halo int) Block {
	w, h := fg.W, fg.H()
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		fgLine := fg.Lines[y]
		bgLine := ""
		if y < len(bg.Lines) {
			bgLine = bg.Lines[y]
		}
		if strings.TrimSpace(ansi.Strip(bgLine)) == "" {
			lines[y] = fgLine
			continue
		}
		fc := parseLineCells(fgLine, w)
		bc := parseLineCells(bgLine, w)
		var blocked []bool
		if halo > 0 {
			blocked = make([]bool, w)
			for x := 0; x < w; x++ {
				if !fc[x].transparent {
					lo := max(0, x-halo)
					hi := min(w-1, x+halo)
					for k := lo; k <= hi; k++ {
						blocked[k] = true
					}
				}
			}
		}
		var out strings.Builder
		out.Grow(len(fgLine) + len(bgLine))
		curSGR := ""
		for x := 0; x < w; x++ {
			c := fc[x]
			if c.cont {
				continue
			}
			allowBG := c.transparent && (halo <= 0 || !blocked[x])
			if allowBG && !bc[x].transparent && !bc[x].cont {
				c = bc[x]
			}
			if c.transparent {
				if curSGR != "" {
					out.WriteString("\x1b[0m")
					curSGR = ""
				}
				out.WriteByte(' ')
				continue
			}
			if c.sgr != curSGR {
				if curSGR != "" {
					out.WriteString("\x1b[0m")
				}
				if c.sgr != "" {
					out.WriteString(c.sgr)
				}
				curSGR = c.sgr
			}
			out.WriteString(c.text)
		}
		if curSGR != "" {
			out.WriteString("\x1b[0m")
		}
		lines[y] = out.String()
	}
	return Block{Lines: lines, W: w, Zones: fg.Zones}
}

// Box draws a rounded border with padding around b.
func Box(b Block, border, bg lipgloss.Style, padX, padY int) Block {
	st := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		BorderForeground(border.GetForeground()).Padding(padY, padX)
	if bgc := bg.GetBackground(); bgc != nil {
		st = st.Background(bgc).BorderBackground(bgc)
	}
	inner := Block{Lines: make([]string, b.H()), W: b.W, Zones: b.Zones}
	for i, l := range b.Lines {
		inner.Lines[i] = padRight(l, b.W)
	}
	out := Text(st.Render(inner.String()))
	out.Zones = shift(b.Zones, 1+padX, 1+padY)
	return out
}

// TitledBox draws a rounded border with an embedded title in the top edge.
// title is pre-styled; right is optional pre-styled right-edge metadata.
func TitledBox(b Block, title, right string, border, bg lipgloss.Style, padX, padY int) Block {
	innerW := b.W
	contentW := innerW + padX*2
	tw := Width(title)
	rw := Width(right)
	minContent := tw + 4
	if rw > 0 {
		minContent += rw + 3
	}
	if contentW < minContent {
		innerW = minContent - padX*2
		contentW = minContent
	}
	bgc := bg.GetBackground()
	bSt := lipgloss.NewStyle().Foreground(border.GetForeground())
	fillSt := lipgloss.NewStyle()
	if bgc != nil {
		bSt = bSt.Background(bgc)
		fillSt = fillSt.Background(bgc)
	}

	var top string
	if tw == 0 && rw == 0 {
		top = bSt.Render("╭" + strings.Repeat("─", contentW) + "╮")
	} else if rw == 0 {
		rem := max(0, contentW-tw-3)
		top = bSt.Render("╭─ ") + title + bSt.Render(" "+strings.Repeat("─", rem)+"╮")
	} else {
		rem := max(1, contentW-tw-rw-6)
		top = bSt.Render("╭─ ") + title + bSt.Render(" "+strings.Repeat("─", rem)+" ") + right + bSt.Render(" ─╮")
	}

	padLine := fillSt.Render(strings.Repeat(" ", contentW))
	side := bSt.Render("│")
	padLR := fillSt.Render(strings.Repeat(" ", padX))
	lines := make([]string, 0, b.H()+2+padY*2)
	lines = append(lines, top)
	for i := 0; i < padY; i++ {
		lines = append(lines, side+padLine+side)
	}
	for _, l := range b.Lines {
		lines = append(lines, side+padLR+padRight(l, innerW)+padLR+side)
	}
	for i := 0; i < padY; i++ {
		lines = append(lines, side+padLine+side)
	}
	lines = append(lines, bSt.Render("╰"+strings.Repeat("─", contentW)+"╯"))
	return Block{
		Lines: lines,
		W:     contentW + 2,
		Zones: shift(b.Zones, 1+padX, 1+padY),
	}
}
