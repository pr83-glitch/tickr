// Package config loads and saves Tickr's settings (TOML) and state (JSON).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// DefaultFont is used when no font is set or the saved one is missing.
const DefaultFont = "pixeloidbold"

type Look struct {
	Font              string  `toml:"font"`
	Color             string  `toml:"color"` // "#RRGGBB", "ansi:0".."ansi:15" or "" (terminal text)
	Gradient          bool    `toml:"gradient"`
	GradientColor     string  `toml:"gradient_color"`
	GradientDirection string  `toml:"gradient_direction"`
	Shadow            bool    `toml:"shadow"`
	ShadowX           int     `toml:"shadow_x"`
	ShadowY           int     `toml:"shadow_y"`
	ShadowStyle       string  `toml:"shadow_style"`
	Scale             float64 `toml:"scale"`
	CharSpacing       int     `toml:"char_spacing"`
	Align             string  `toml:"align"`
	Theme             string  `toml:"theme"`
	Accent            string  `toml:"accent"` // "" = use the theme's accent
	Background        string  `toml:"background"`
	BackgroundColor   string  `toml:"background_color"` // "" = dimmer clock colour
}

type Clock struct {
	Hour24 bool `toml:"hour24"`
	// LeadingZero pads the first number: 09:05 instead of 9:05 (also timers).
	LeadingZero bool   `toml:"leading_zero"`
	Seconds     bool   `toml:"seconds"`
	ShowDay     bool   `toml:"show_day"`
	ShowDate    bool   `toml:"show_date"`
	ShowWeek    bool   `toml:"show_week"`
	ShowWeather bool   `toml:"show_weather"`
	DateFormat  string `toml:"date_format"`
	ZenOnStart  bool   `toml:"zen_on_start"`
}

type Weather struct {
	// Auto: use the city of the system timezone (e.g. Europe/London → London).
	Auto bool `toml:"auto"`
	// City, Latitude, Longitude: the city picked by hand. Kept while Auto is
	// on, so switching back to it does not lose it.
	City      string  `toml:"city"`
	Latitude  float64 `toml:"latitude"`
	Longitude float64 `toml:"longitude"`
	// AutoCity and its position cache the last timezone city lookup.
	AutoCity       string  `toml:"auto_city"`
	AutoLatitude   float64 `toml:"auto_latitude"`
	AutoLongitude  float64 `toml:"auto_longitude"`
	RefreshMinutes int     `toml:"refresh_minutes"`
}

type Pomodoro struct {
	Focus           int  `toml:"focus"`
	ShortBreak      int  `toml:"short_break"`
	LongBreak       int  `toml:"long_break"`
	Rounds          int  `toml:"rounds"`
	AutoStartBreaks bool `toml:"auto_start_breaks"`
	AutoStartFocus  bool `toml:"auto_start_focus"`
}

type Alerts struct {
	Sound         bool `toml:"sound"`
	Notifications bool `toml:"notifications"`
}

// Config is the whole settings file.
type Config struct {
	Look     Look     `toml:"look"`
	Clock    Clock    `toml:"clock"`
	Weather  Weather  `toml:"weather"`
	Pomodoro Pomodoro `toml:"pomodoro"`
	Alerts   Alerts   `toml:"alerts"`
}

// Default returns the built-in settings.
func Default() Config {
	return Config{
		Look: Look{
			Font: DefaultFont, Color: "ansi:4", Gradient: false, GradientColor: "ansi:4",
			GradientDirection: "left-right", Shadow: true, ShadowX: 1, ShadowY: 1,
			ShadowStyle: "medium", Scale: 1, CharSpacing: 1, Align: "center",
			Theme: "system", Accent: "", Background: "world-map", BackgroundColor: "",
		},
		Clock: Clock{
			Hour24: false, LeadingZero: false, Seconds: true, ShowDay: true, ShowDate: true, ShowWeek: true,
			ShowWeather: true, DateFormat: DateFormats[0].Layout,
		},
		Weather:  Weather{Auto: true, RefreshMinutes: 30},
		Pomodoro: Pomodoro{Focus: 25, ShortBreak: 5, LongBreak: 15, Rounds: 4, AutoStartBreaks: true},
		Alerts:   Alerts{Sound: true, Notifications: true},
	}
}

// DateFormat is a named Go time layout.
type DateFormat struct{ Layout, Example string }

// DateFormats offered in Customize.
var DateFormats = []DateFormat{
	{"2 January 2006", "11 November 2026"},
	{"January 2, 2006", "November 11, 2026"},
	{"2006-01-02", "2026-11-11"},
	{"02/01/2006", "11/11/2026"},
	{"Mon 2 Jan", "Wed 11 Nov"},
}

var (
	Directions   = []string{"left-right", "right-left", "up-down", "down-up"}
	ShadowStyles = []string{"light", "medium", "dark"}
	Scales       = []float64{0.5, 1, 2, 4}
	Aligns       = []string{"left", "center", "right"}
	Refreshes    = []int{15, 30, 60}
	Backgrounds  = []string{"none", "world-map", "mountains", "waves", "topography", "starfield", "grid"}
)

var hexRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// ValidHex reports whether s looks like #RRGGBB.
func ValidHex(s string) bool { return hexRe.MatchString(s) }

var ansiRe = regexp.MustCompile(`^ansi:(1[0-5]|[0-9])$`)

// ValidColor reports whether s is a colour Tickr understands: "#RRGGBB",
// "ansi:N" (terminal colour 0-15) or "" (terminal default).
func ValidColor(s string) bool { return s == "" || hexRe.MatchString(s) || ansiRe.MatchString(s) }

// KnownThemes is filled in by the theme package; Normalize uses it to
// replace unknown theme names with the first one ("system").
var KnownThemes []string

func oneOf(s string, list []string, def string) string {
	for _, v := range list {
		if v == s {
			return s
		}
	}
	return def
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(v, hi))
}

// Normalize fixes out-of-range values so the rest of the app can trust them.
func (c *Config) Normalize() {
	d := Default()
	l := &c.Look
	if strings.TrimSpace(l.Font) == "" {
		l.Font = d.Look.Font
	}
	if !ValidColor(l.Color) {
		l.Color = d.Look.Color
	}
	if !ValidColor(l.GradientColor) {
		l.GradientColor = d.Look.GradientColor
	}
	if !ValidColor(l.Accent) {
		l.Accent = d.Look.Accent
	}
	l.Background = oneOf(l.Background, Backgrounds, d.Look.Background)
	if !ValidColor(l.BackgroundColor) {
		l.BackgroundColor = d.Look.BackgroundColor
	}
	l.GradientDirection = oneOf(l.GradientDirection, Directions, d.Look.GradientDirection)
	l.ShadowStyle = oneOf(l.ShadowStyle, ShadowStyles, d.Look.ShadowStyle)
	l.Align = oneOf(l.Align, Aligns, d.Look.Align)
	l.ShadowX = clampInt(l.ShadowX, -5, 5)
	l.ShadowY = clampInt(l.ShadowY, -5, 5)
	l.CharSpacing = clampInt(l.CharSpacing, 0, 10)
	okScale := false
	for _, s := range Scales {
		if s == l.Scale {
			okScale = true
		}
	}
	if !okScale {
		l.Scale = 1
	}
	if len(KnownThemes) > 0 {
		l.Theme = oneOf(l.Theme, KnownThemes, KnownThemes[0])
	} else if l.Theme == "" {
		l.Theme = d.Look.Theme
	}
	if c.Clock.DateFormat == "" {
		c.Clock.DateFormat = d.Clock.DateFormat
	}
	w := &c.Weather
	if w.RefreshMinutes != 15 && w.RefreshMinutes != 30 && w.RefreshMinutes != 60 {
		w.RefreshMinutes = 30
	}
	p := &c.Pomodoro
	p.Focus = clampInt(p.Focus, 1, 180)
	p.ShortBreak = clampInt(p.ShortBreak, 1, 60)
	p.LongBreak = clampInt(p.LongBreak, 1, 120)
	p.Rounds = clampInt(p.Rounds, 1, 12)
}

// ConfigDir returns $XDG_CONFIG_HOME/tickr (or ~/.config/tickr).
func ConfigDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "tickr")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "tickr")
}

// StateDir returns $XDG_STATE_HOME/tickr (or ~/.local/state/tickr).
func StateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "tickr")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "tickr")
}

// Path is the config file location.
func Path() string { return filepath.Join(ConfigDir(), "config.toml") }

// ErrDamaged is returned (wrapped) when the file could not be parsed.
var ErrDamaged = errors.New("config file is damaged")

// Load reads path. A missing file gives defaults and creates it. A damaged
// file is renamed to config.toml.bad and defaults are used; the returned error
// says so (the config is still usable).
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, Save(path, cfg)
	}
	if err != nil {
		return cfg, err
	}
	if _, perr := toml.Decode(string(data), &cfg); perr != nil {
		cfg = Default()
		bad := BadName(path)
		if rerr := os.Rename(path, bad); rerr != nil {
			return cfg, fmt.Errorf("%w (%v); could not back it up: %v", ErrDamaged, perr, rerr)
		}
		_ = Save(path, cfg)
		return cfg, fmt.Errorf("%w; saved a copy as %s", ErrDamaged, filepath.Base(bad))
	}
	cfg.Normalize()
	return cfg, nil
}

// BadName is where a damaged file is kept: path.bad, or path.bad-<time> when
// an older .bad copy exists (it is never overwritten).
func BadName(path string) string {
	bad := path + ".bad"
	if _, err := os.Lstat(bad); err == nil {
		bad += "-" + time.Now().Format("20060102-150405")
	}
	return bad
}

// Save writes atomically: temp file in the same folder, then rename.
func Save(path string, cfg Config) error {
	var buf bytes.Buffer
	buf.WriteString("# Tickr settings. Most of these can be changed in the app (press c).\n\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	return WriteAtomic(path, buf.Bytes())
}

// followLink returns the file a symlink points to (dotfile managers link
// config files), so saving updates that file instead of replacing the link.
func followLink(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	if t, err := os.Readlink(path); err == nil { // the target does not exist yet
		if !filepath.IsAbs(t) {
			t = filepath.Join(filepath.Dir(path), t)
		}
		return t
	}
	return path
}

// WriteAtomic writes data to path via a temp file and rename. Symlinks are
// followed and an existing file keeps its permissions.
func WriteAtomic(path string, data []byte) error {
	path = followLink(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if st, err := os.Stat(path); err == nil {
		_ = os.Chmod(tmp, st.Mode().Perm())
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// FontsDir is where custom .ttf/.otf fonts are read from: $TICKR_FONTS_DIR,
// or the "fonts" folder next to the config file.
func FontsDir() string {
	if d := os.Getenv("TICKR_FONTS_DIR"); d != "" {
		return d
	}
	return filepath.Join(ConfigDir(), "fonts")
}
