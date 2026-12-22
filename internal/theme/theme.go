// Package theme holds the colour themes, the colour palette and UI colours.
//
// Colours are strings: "#RRGGBB", "ansi:N" (one of the terminal's 16 colours,
// N = 0..15) or "" (the terminal's default text colour). The "system" theme
// only uses terminal colours, so Tickr matches whatever the terminal uses.
package theme

import (
	"image/color"
	"math/rand/v2"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"tickr/internal/config"
)

// Theme is a complete colour scheme: interface colours, background and the
// default clock colours.
type Theme struct {
	Name  string // saved in the config
	Label string // shown in Customize

	BG    string // "" = terminal background
	FG    string // normal text
	Dim   string // helper text
	Faint string // rules, inactive digits
	Hover string // background under the mouse
	Acc   string // accent
	Warn  string // errors, cancel, system warning
	Calm  string // pomodoro breaks

	Clock    string // clock colour
	Gradient string // gradient end colour ("" = no gradient)
	Calm2    string // break gradient end
	Warn2    string // warning gradient end
}

// Themes: System first (the default), then 14 well-known colour schemes.
var Themes = []Theme{
	{Name: "system", Label: "System", BG: "", FG: "", Dim: "ansi:7", Faint: "ansi:8", Hover: "ansi:8",
		Acc: "ansi:4", Warn: "ansi:1", Calm: "ansi:2", Clock: "ansi:4", Gradient: "", Calm2: "", Warn2: ""},
	{Name: "catppuccin-mocha", Label: "Catppuccin Mocha", BG: "#1E1E2E", FG: "#CDD6F4", Dim: "#A6ADC8", Faint: "#585B70", Hover: "#313244",
		Acc: "#CBA6F7", Warn: "#F38BA8", Calm: "#A6E3A1", Clock: "#89B4FA", Gradient: "#CBA6F7", Calm2: "#94E2D5", Warn2: "#FAB387"},
	{Name: "catppuccin-macchiato", Label: "Catppuccin Macchiato", BG: "#24273A", FG: "#CAD3F5", Dim: "#A5ADCB", Faint: "#5B6078", Hover: "#363A4F",
		Acc: "#C6A0F6", Warn: "#ED8796", Calm: "#A6DA95", Clock: "#8AADF4", Gradient: "#F5BDE6", Calm2: "#8BD5CA", Warn2: "#F5A97F"},
	{Name: "catppuccin-latte", Label: "Catppuccin Latte", BG: "#EFF1F5", FG: "#4C4F69", Dim: "#6C6F85", Faint: "#ACB0BE", Hover: "#CCD0DA",
		Acc: "#8839EF", Warn: "#D20F39", Calm: "#40A02B", Clock: "#1E66F5", Gradient: "#8839EF", Calm2: "#179299", Warn2: "#FE640B"},
	{Name: "tokyo-night", Label: "Tokyo Night", BG: "#1A1B26", FG: "#C0CAF5", Dim: "#9AA5CE", Faint: "#414868", Hover: "#283457",
		Acc: "#7AA2F7", Warn: "#F7768E", Calm: "#9ECE6A", Clock: "#7AA2F7", Gradient: "#BB9AF7", Calm2: "#73DACA", Warn2: "#FF9E64"},
	{Name: "tokyo-night-storm", Label: "Tokyo Night Storm", BG: "#24283B", FG: "#C0CAF5", Dim: "#9AA5CE", Faint: "#414868", Hover: "#2E3C64",
		Acc: "#BB9AF7", Warn: "#F7768E", Calm: "#9ECE6A", Clock: "#7DCFFF", Gradient: "#BB9AF7", Calm2: "#73DACA", Warn2: "#FF9E64"},
	{Name: "nord", Label: "Nord", BG: "#2E3440", FG: "#D8DEE9", Dim: "#A3ABB9", Faint: "#4C566A", Hover: "#3B4252",
		Acc: "#88C0D0", Warn: "#BF616A", Calm: "#A3BE8C", Clock: "#8FBCBB", Gradient: "#5E81AC", Calm2: "#88C0D0", Warn2: "#D08770"},
	{Name: "dracula", Label: "Dracula", BG: "#282A36", FG: "#F8F8F2", Dim: "#A0A6C4", Faint: "#44475A", Hover: "#44475A",
		Acc: "#BD93F9", Warn: "#FF5555", Calm: "#50FA7B", Clock: "#FF79C6", Gradient: "#BD93F9", Calm2: "#8BE9FD", Warn2: "#FFB86C"},
	{Name: "gruvbox-dark", Label: "Gruvbox Dark", BG: "#282828", FG: "#EBDBB2", Dim: "#A89984", Faint: "#504945", Hover: "#3C3836",
		Acc: "#FABD2F", Warn: "#FB4934", Calm: "#B8BB26", Clock: "#FABD2F", Gradient: "#FE8019", Calm2: "#8EC07C", Warn2: "#FE8019"},
	{Name: "gruvbox-light", Label: "Gruvbox Light", BG: "#FBF1C7", FG: "#3C3836", Dim: "#7C6F64", Faint: "#D5C4A1", Hover: "#EBDBB2",
		Acc: "#AF3A03", Warn: "#9D0006", Calm: "#79740E", Clock: "#B57614", Gradient: "#AF3A03", Calm2: "#427B58", Warn2: "#AF3A03"},
	{Name: "solarized-dark", Label: "Solarized Dark", BG: "#002B36", FG: "#93A1A1", Dim: "#839496", Faint: "#586E75", Hover: "#073642",
		Acc: "#268BD2", Warn: "#DC322F", Calm: "#859900", Clock: "#B58900", Gradient: "#CB4B16", Calm2: "#2AA198", Warn2: "#CB4B16"},
	{Name: "one-dark", Label: "One Dark", BG: "#282C34", FG: "#ABB2BF", Dim: "#8B92A0", Faint: "#4B5263", Hover: "#3E4451",
		Acc: "#61AFEF", Warn: "#E06C75", Calm: "#98C379", Clock: "#61AFEF", Gradient: "#C678DD", Calm2: "#56B6C2", Warn2: "#D19A66"},
	{Name: "rose-pine", Label: "Rosé Pine", BG: "#191724", FG: "#E0DEF4", Dim: "#908CAA", Faint: "#403D52", Hover: "#26233A",
		Acc: "#EBBCBA", Warn: "#EB6F92", Calm: "#9CCFD8", Clock: "#EBBCBA", Gradient: "#C4A7E7", Calm2: "#31748F", Warn2: "#F6C177"},
	{Name: "kanagawa", Label: "Kanagawa", BG: "#1F1F28", FG: "#DCD7BA", Dim: "#9E9B93", Faint: "#54546D", Hover: "#2D4F67",
		Acc: "#7E9CD8", Warn: "#E46876", Calm: "#98BB6C", Clock: "#7E9CD8", Gradient: "#957FB8", Calm2: "#7AA89F", Warn2: "#FFA066"},
	{Name: "everforest", Label: "Everforest", BG: "#2D353B", FG: "#D3C6AA", Dim: "#9DA9A0", Faint: "#475258", Hover: "#3D484D",
		Acc: "#A7C080", Warn: "#E67E80", Calm: "#83C092", Clock: "#A7C080", Gradient: "#83C092", Calm2: "#7FBBB3", Warn2: "#E69875"},
}

func init() { config.KnownThemes = Names() }

// Default is the theme used when none (or an unknown one) is set.
const Default = "system"

// ByName returns the theme with that name, or System.
func ByName(name string) Theme {
	for _, t := range Themes {
		if t.Name == name {
			return t
		}
	}
	return Themes[0]
}

// Names lists the theme names in order.
func Names() []string {
	out := make([]string, len(Themes))
	for i, t := range Themes {
		out[i] = t.Name
	}
	return out
}

// Apply sets the theme and copies its clock colours onto look. The accent is
// reset to follow the theme.
func Apply(look *config.Look, name string) {
	t := ByName(name)
	look.Theme = t.Name
	look.Color = t.Clock
	look.Gradient = t.Gradient != ""
	if t.Gradient != "" {
		look.GradientColor = t.Gradient
	} else {
		look.GradientColor = t.Clock
	}
	look.Accent = ""
}

// Swatch is a named colour.
type Swatch struct{ Name, Value string }

// Palette: the terminal's 16 colours first, then fixed colours (the 14
// ANSI-style colours from bit plus a few extras).
var Palette = []Swatch{
	{"Terminal black", "ansi:0"}, {"Terminal red", "ansi:1"}, {"Terminal green", "ansi:2"}, {"Terminal yellow", "ansi:3"},
	{"Terminal blue", "ansi:4"}, {"Terminal magenta", "ansi:5"}, {"Terminal cyan", "ansi:6"}, {"Terminal white", "ansi:7"},
	{"Terminal grey", "ansi:8"}, {"Terminal bright red", "ansi:9"}, {"Terminal bright green", "ansi:10"},
	{"Terminal bright yellow", "ansi:11"}, {"Terminal bright blue", "ansi:12"}, {"Terminal bright magenta", "ansi:13"},
	{"Terminal bright cyan", "ansi:14"}, {"Terminal bright white", "ansi:15"},
	{"Red", "#CD3131"}, {"Green", "#0DBC79"}, {"Yellow", "#E5E510"}, {"Blue", "#2472C8"},
	{"Magenta", "#BC3FBC"}, {"Cyan", "#11A8CD"}, {"Light grey", "#E5E5E5"}, {"Grey", "#808080"},
	{"Pink", "#FF9999"}, {"Mint", "#99FF99"}, {"Cream", "#FFFF99"}, {"Sky", "#66BBFF"},
	{"Orchid", "#FF99FF"}, {"Ice", "#99FFFF"}, {"White", "#FFFFFF"},
	{"Amber", "#F5A623"}, {"Rose", "#E94E77"}, {"Violet", "#8E6CEF"}, {"Lime", "#A6E22E"},
	{"Coral", "#FF6F59"}, {"Teal", "#2EC4B6"},
}

// PaletteIndex returns the swatch index for a colour, or -1.
func PaletteIndex(c string) int {
	for i, s := range Palette {
		if strings.EqualFold(s.Value, c) {
			return i
		}
	}
	return -1
}

// NameOf returns a swatch name or the colour itself.
func NameOf(c string) string {
	if c == "" {
		return "Terminal text"
	}
	if i := PaletteIndex(c); i >= 0 {
		return Palette[i].Name
	}
	return c
}

// Random picks a random colour pair, gradient direction and shadow.
func Random(look *config.Look, r *rand.Rand) {
	hex := Palette[16:] // gradients need fixed colours
	a := hex[r.IntN(len(hex))].Value
	b := hex[r.IntN(len(hex))].Value
	for b == a {
		b = hex[r.IntN(len(hex))].Value
	}
	look.Color, look.GradientColor = a, b
	look.Gradient = r.IntN(4) != 0
	look.GradientDirection = config.Directions[r.IntN(len(config.Directions))]
	look.Shadow = r.IntN(3) != 0
	look.ShadowStyle = config.ShadowStyles[r.IntN(len(config.ShadowStyles))]
	look.ShadowX = r.IntN(3) - 1
	look.ShadowY = r.IntN(2)
	if look.ShadowX == 0 && look.ShadowY == 0 {
		look.ShadowY = 1
	}
}

// Color turns a colour string into a lipgloss colour. "" is the terminal's
// default colour.
func Color(s string) color.Color {
	if s == "" {
		return lipgloss.NoColor{}
	}
	if n, ok := ANSI(s); ok {
		return lipgloss.Color(strconv.Itoa(n))
	}
	return lipgloss.Color(s)
}

// ANSI reports whether s is "ansi:N" and returns N.
func ANSI(s string) (int, bool) {
	rest, ok := strings.CutPrefix(s, "ansi:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 0 || n > 15 {
		return 0, false
	}
	return n, true
}

// UI colours used by the chrome (tab bar, buttons, key bar) and the colour
// strings used for big text that is not the clock.
type UI struct {
	Accent color.Color
	Text   color.Color
	Dim    color.Color
	Faint  color.Color
	Hover  color.Color
	Calm   color.Color // pomodoro breaks
	Warn   color.Color
	OnAcc  color.Color // text drawn on an accent background
	OnWarn color.Color // text drawn on a warning background
	BG     color.Color // nil = terminal background
	System bool        // true when using the terminal's own 16-color palette
	DarkBG bool        // terminal darkness hint when System is true

	T Theme // the raw strings
}

// NewUI builds UI colours for a theme. accent overrides the theme's accent
// when not empty.
func NewUI(name, accent string) UI {
	return NewUIForBG(name, accent, true)
}

// NewUIForBG builds UI colours with knowledge of whether the terminal
// background is dark (only matters for the "system" theme).
func NewUIForBG(name, accent string, darkBG bool) UI {
	t := ByName(name)
	if accent != "" {
		t.Acc = accent
	}
	u := UI{
		Accent: Color(t.Acc), Text: Color(t.FG), Dim: Color(t.Dim), Faint: Color(t.Faint),
		Hover: Color(t.Hover), Calm: Color(t.Calm), Warn: Color(t.Warn),
		System: t.BG == "", DarkBG: darkBG, T: t,
	}
	if t.BG == "" {
		if darkBG {
			u.OnAcc = lipgloss.Color("0")
			u.OnWarn = lipgloss.Color("0")
		} else {
			u.OnAcc = lipgloss.Color("15")
			u.OnWarn = lipgloss.Color("15")
		}
	} else {
		u.OnAcc = Color(t.BG)
		u.OnWarn = Color(t.BG)
		u.BG = Color(t.BG)
	}
	return u
}
