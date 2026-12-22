package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMissingFileCreatesDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "tickr", "config.toml")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg != Default() {
		t.Fatal("not defaults")
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("file not created")
	}
}

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	cfg := Default()
	cfg.Look.Font = "dogica"
	cfg.Look.Scale = 2
	cfg.Clock.ShowWeek = false
	cfg.Weather.City = "London"
	cfg.Weather.Latitude = 51.51
	cfg.Pomodoro.Rounds = 3
	if err := Save(p, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != cfg {
		t.Fatalf("round trip mismatch:\n%+v\n%+v", got, cfg)
	}
}

func TestDamagedFileBackedUp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(p, []byte("[look\nfont = "), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if !errors.Is(err, ErrDamaged) {
		t.Fatalf("want ErrDamaged, got %v", err)
	}
	if cfg != Default() {
		t.Fatal("not defaults")
	}
	bad, rerr := os.ReadFile(p + ".bad")
	if rerr != nil || string(bad) != "[look\nfont = " {
		t.Fatal("damaged file not kept as .bad")
	}
}

func TestNormalize(t *testing.T) {
	c := Default()
	c.Look.Color = "red"
	c.Look.ShadowX = 99
	c.Look.Scale = 3
	c.Look.Align = "middle"
	c.Pomodoro.Focus = 0
	c.Normalize()
	d := Default()
	if c.Look.Color != d.Look.Color || c.Look.ShadowX != 5 || c.Look.Scale != 1 || c.Look.Align != "center" || c.Pomodoro.Focus != 1 {
		t.Fatalf("normalize: %+v", c)
	}
}

func TestStateRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	s := State{PomodoroDate: "2026-11-11", PomodoroToday: 3,
		Weather: &WeatherReading{City: "London", TempC: 24.5, Code: 2, IsDay: true, At: time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)}}
	if err := SaveState(p, s); err != nil {
		t.Fatal(err)
	}
	got := LoadState(p)
	if got.PomodoroToday != 3 || got.Weather == nil || got.Weather.City != "London" || !got.Weather.At.Equal(s.Weather.At) {
		t.Fatalf("%+v", got)
	}
}

func TestDamagedFilesNeverOverwriteOldCopies(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	os.WriteFile(p, []byte("first = [broken"), 0o644)
	Load(p)
	os.WriteFile(p, []byte("second = [broken"), 0o644)
	Load(p)
	m, _ := filepath.Glob(p + ".bad*")
	if len(m) != 2 {
		t.Fatalf("want 2 kept copies, got %v", m)
	}
	sp := filepath.Join(dir, "state.json")
	os.WriteFile(sp, []byte("{broken"), 0o644)
	LoadState(sp)
	if _, err := os.Stat(sp + ".bad"); err != nil {
		t.Fatal("damaged state not kept")
	}
}
