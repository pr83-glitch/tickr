package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Input is a one-line text field with full cursor navigation.
type Input struct {
	Value string
	Max   int
	Pos   int // rune index; <0 or >len is clamped to end on use
	init  bool
}

func (in *Input) clampPos() []rune {
	r := []rune(in.Value)
	if !in.init {
		in.Pos = len(r)
		in.init = true
	}
	if in.Pos < 0 {
		in.Pos = 0
	}
	if in.Pos > len(r) {
		in.Pos = len(r)
	}
	return r
}

// Clear resets the value and cursor.
func (in *Input) Clear() {
	in.Value = ""
	in.Pos = 0
	in.init = true
}

// Key edits the value. It returns true when it used the key.
func (in *Input) Key(k tea.KeyPressMsg) bool {
	r := in.clampPos()
	switch k.String() {
	case "left":
		if in.Pos > 0 {
			in.Pos--
		}
		return true
	case "right":
		if in.Pos < len(r) {
			in.Pos++
		}
		return true
	case "home", "ctrl+a":
		in.Pos = 0
		return true
	case "end", "ctrl+e":
		in.Pos = len(r)
		return true
	case "backspace":
		if in.Pos > 0 {
			r = append(r[:in.Pos-1], r[in.Pos:]...)
			in.Pos--
			in.Value = string(r)
		}
		return true
	case "delete":
		if in.Pos < len(r) {
			r = append(r[:in.Pos], r[in.Pos+1:]...)
			in.Value = string(r)
		}
		return true
	case "ctrl+u":
		in.Value = string(r[in.Pos:])
		in.Pos = 0
		return true
	case "ctrl+k":
		in.Value = string(r[:in.Pos])
		return true
	case "ctrl+w":
		p := in.Pos
		for p > 0 && r[p-1] == ' ' {
			p--
		}
		for p > 0 && r[p-1] != ' ' {
			p--
		}
		r = append(r[:p], r[in.Pos:]...)
		in.Pos = p
		in.Value = string(r)
		return true
	case "space":
		return in.insert(" ")
	}
	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		return in.insert(k.Text)
	}
	return false
}

func (in *Input) insert(s string) bool {
	for _, ch := range s {
		if !unicode.IsPrint(ch) {
			return false
		}
	}
	r := in.clampPos()
	add := []rune(s)
	if in.Max > 0 && len(r)+len(add) > in.Max {
		return true
	}
	out := make([]rune, 0, len(r)+len(add))
	out = append(out, r[:in.Pos]...)
	out = append(out, add...)
	out = append(out, r[in.Pos:]...)
	in.Pos += len(add)
	in.Value = string(out)
	return true
}

// View draws the field with a crisp cursor and accent underline, width w.
func (in *Input) View(c *Ctx, w int) Block {
	r := in.clampPos()
	prefix := Fg(c.UI.Accent).Bold(true).Render("› ")
	avail := max(1, w-3) // 2 for prefix, 1 for end cursor
	start := 0
	if in.Pos > avail {
		start = in.Pos - avail
	}
	end := min(len(r), start+avail)
	vis := r[start:end]
	rel := in.Pos - start

	before := string(vis[:rel])
	var cursor, after string
	if rel < len(vis) {
		cursor = lipgloss.NewStyle().Background(c.UI.Accent).Foreground(c.UI.OnAcc).Render(string(vis[rel]))
		after = Fg(c.UI.Text).Render(string(vis[rel+1:]))
	} else {
		cursor = Fg(c.UI.Accent).Bold(true).Render("▏")
	}
	line := prefix + Fg(c.UI.Text).Render(before) + cursor + after
	if rem := w - Width(line); rem > 0 {
		line += strings.Repeat(" ", rem)
	}
	under := Fg(c.UI.Accent).Render(strings.Repeat("─", w))
	return VJoin(Start, Text(line), Text(under))
}
