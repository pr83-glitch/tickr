package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tickr/internal/ui"
)

type dlgButton struct {
	label string
	kind  ui.ButtonKind
	act   func() tea.Cmd
}

// Dialog is a modal box: confirm, message or text input.
type Dialog struct {
	Title   string
	Body    string
	Hint    string
	Input   *ui.Input
	Err     string
	Buttons []dlgButton
	Focus   int
	Cancel  int // button index used by Esc
	Submit  func(string) (string, tea.Cmd)
}

func (m *Model) closeDialog() { m.dialog = nil }

// openConfirm asks yes/no; No is focused and is the default.
func (m *Model) openConfirm(title, body, yes string, onYes func() tea.Cmd) {
	m.dialog = &Dialog{Title: title, Body: body, Cancel: 0, Focus: 0,
		Buttons: []dlgButton{
			{"No", ui.Plain, func() tea.Cmd { m.closeDialog(); return nil }},
			{yes, ui.Danger, func() tea.Cmd { m.closeDialog(); return onYes() }},
		}}
}

func (m *Model) openMessage(title, body string) {
	m.dialog = &Dialog{Title: title, Body: body,
		Buttons: []dlgButton{{"OK", ui.Primary, func() tea.Cmd { m.closeDialog(); return nil }}}}
}

func (m *Model) openInput(title, hint, value string, submit func(string) (string, tea.Cmd)) {
	d := &Dialog{Title: title, Hint: hint, Input: &ui.Input{Value: value, Max: 60}, Submit: submit, Focus: 1}
	d.Buttons = []dlgButton{
		{"Cancel", ui.Plain, func() tea.Cmd { m.closeDialog(); return nil }},
		{"OK", ui.Primary, func() tea.Cmd { return m.submitDialog(d) }},
	}
	m.dialog = d
}

func (m *Model) submitDialog(d *Dialog) tea.Cmd {
	if d.Submit == nil {
		m.closeDialog()
		return nil
	}
	errMsg, cmd := d.Submit(d.Input.Value)
	if errMsg != "" {
		d.Err = errMsg
		return nil
	}
	if m.dialog == d {
		m.closeDialog()
	}
	return cmd
}

func (m *Model) dialogKey(k tea.KeyPressMsg) tea.Cmd {
	d := m.dialog
	key := k.String()
	switch key {
	case "esc":
		return d.Buttons[d.Cancel].act()
	case "ctrl+c":
		// A second Ctrl+C on "Quit Tickr?" means yes.
		if d.Title == "Quit Tickr?" && len(d.Buttons) == 2 {
			return d.Buttons[1].act()
		}
		return m.quit()
	case "enter":
		if d.Input != nil {
			if d.Focus == d.Cancel {
				return d.Buttons[d.Cancel].act()
			}
			return m.submitDialog(d)
		}
		return d.Buttons[d.Focus].act()
	case "tab":
		d.Focus = (d.Focus + 1) % len(d.Buttons)
		return nil
	case "shift+tab":
		d.Focus = (d.Focus - 1 + len(d.Buttons)) % len(d.Buttons)
		return nil
	}
	// When typing in an input dialog, arrow keys and Home/End move the text
	// cursor instead of switching buttons.
	if d.Input != nil {
		if d.Input.Key(k) {
			d.Err = ""
			d.Focus = 1 // keep OK as Enter action while editing
		}
		return nil
	}
	switch key {
	case "right", "l":
		d.Focus = (d.Focus + 1) % len(d.Buttons)
	case "left", "h":
		d.Focus = (d.Focus - 1 + len(d.Buttons)) % len(d.Buttons)
	case "y":
		if len(d.Buttons) == 2 {
			return d.Buttons[1].act()
		}
	case "n":
		return d.Buttons[d.Cancel].act()
	case "space":
		return d.Buttons[d.Focus].act()
	}
	return nil
}

func (m *Model) dialogView(c *ui.Ctx, maxW int) ui.Block {
	d := m.dialog
	w := max(24, min(60, maxW-6))
	var parts []ui.Block
	if d.Body != "" {
		for _, l := range strings.Split(d.Body, "\n") {
			if l == "" {
				parts = append(parts, ui.Spacer(1))
			} else {
				parts = append(parts, c.Plain(wrap(l, w)))
			}
		}
	}
	if d.Hint != "" {
		if len(parts) > 0 {
			parts = append(parts, ui.Spacer(1))
		}
		parts = append(parts, c.Dim(wrap(d.Hint, w)))
	}
	if d.Input != nil {
		if len(parts) > 0 {
			parts = append(parts, ui.Spacer(1))
		}
		parts = append(parts, d.Input.View(c, w))
	}
	if d.Err != "" {
		parts = append(parts, ui.Text(lipgloss.NewStyle().Foreground(c.UI.Warn).Bold(true).Render("⚠ "+wrap(d.Err, max(8, w-2)))))
	}
	cc := *c
	cc.Focus = "dlg-btn-" + string(rune('0'+d.Focus))
	var btns []ui.Block
	for i, b := range d.Buttons {
		i, b := i, b
		btns = append(btns, cc.Button("dlg-btn-"+string(rune('0'+i)), b.label, b.kind, func() tea.Cmd {
			d.Focus = i
			return b.act()
		}))
	}
	btnRow := ui.HJoin(2, btns...)
	var keyHint string
	switch {
	case d.Input != nil:
		keyHint = "Enter confirm · Esc cancel"
	case len(d.Buttons) == 2:
		keyHint = "←→/Tab choose · Enter confirm · Esc cancel"
	default:
		keyHint = "Enter / Esc close"
	}
	parts = append(parts, ui.Spacer(1), btnRow, c.Faint(wrap(keyHint, w)))
	inner := ui.VJoin(ui.Start, parts...)
	inner = ui.VJoin(ui.Start, inner, ui.Empty(min(w, max(inner.W, 34)), 0))
	title := lipgloss.NewStyle().Foreground(c.UI.Accent).Bold(true).Render(d.Title)
	bg := lipgloss.NewStyle()
	if c.UI.BG != nil {
		bg = bg.Background(c.UI.BG)
	}
	return ui.TitledBox(inner, title, "", lipgloss.NewStyle().Foreground(c.UI.Accent), bg, 2, 1)
}

// wrap breaks text into lines of at most w columns at spaces.
func wrap(s string, w int) string {
	if w <= 0 || ui.Width(s) <= w {
		return s
	}
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && ui.Width(line)+1+ui.Width(word) > w {
			out = append(out, line)
			line = word
			continue
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
