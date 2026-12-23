package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"

	"github.com/BurntSushi/toml"
)

// SaveMerged writes the settings this window changed (mine compared with
// base) on top of what is in the file now, so another open Tickr window, or
// an edit made by hand, is not undone. A file that cannot be read is left
// alone and reported; a damaged one is kept as .bad (see BadName).
func SaveMerged(path string, base, mine Config) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Save(path, mine)
	}
	if err != nil {
		return err
	}
	disk := Default()
	if _, perr := toml.Decode(string(data), &disk); perr != nil {
		if rerr := os.Rename(path, BadName(path)); rerr != nil {
			return fmt.Errorf("%w (%v); could not back it up: %v", ErrDamaged, perr, rerr)
		}
		return Save(path, mine)
	}
	disk.Normalize()
	return Save(path, Merge(base, mine, disk))
}

// Merge returns disk with every setting that differs between base and mine
// taken from mine. Settings that belong together are taken together.
func Merge(base, mine, disk Config) Config {
	out := disk
	b, m, o := reflect.ValueOf(base), reflect.ValueOf(mine), reflect.ValueOf(&out).Elem()
	for i := range m.NumField() {
		for j := range m.Field(i).NumField() {
			if v := m.Field(i).Field(j); !v.Equal(b.Field(i).Field(j)) {
				o.Field(i).Field(j).Set(v)
			}
		}
	}
	if mine.Look.Theme != base.Look.Theme { // a theme sets its own colours
		l := mine.Look
		out.Look.Color, out.Look.Gradient, out.Look.GradientColor, out.Look.Accent = l.Color, l.Gradient, l.GradientColor, l.Accent
	}
	w, bw := mine.Weather, base.Weather
	if w.City != bw.City || w.Latitude != bw.Latitude || w.Longitude != bw.Longitude {
		out.Weather.City, out.Weather.Latitude, out.Weather.Longitude = w.City, w.Latitude, w.Longitude
	}
	if w.AutoCity != bw.AutoCity || w.AutoLatitude != bw.AutoLatitude || w.AutoLongitude != bw.AutoLongitude {
		out.Weather.AutoCity, out.Weather.AutoLatitude, out.Weather.AutoLongitude = w.AutoCity, w.AutoLatitude, w.AutoLongitude
	}
	return out
}

// MergeState combines this window's state with the file's: focus rounds
// finished here since base are added to the file's count for the same day,
// and the newest weather reading wins.
func MergeState(base, mine, disk State) State {
	out := mine
	if disk.PomodoroDate == mine.PomodoroDate {
		added := mine.PomodoroToday
		if base.PomodoroDate == mine.PomodoroDate {
			added -= base.PomodoroToday
		}
		out.PomodoroToday = disk.PomodoroToday + max(0, added)
	}
	if disk.Weather != nil && (mine.Weather == nil || disk.Weather.At.After(mine.Weather.At)) {
		out.Weather = disk.Weather
	}
	return out
}
