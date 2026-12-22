package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// WeatherReading is the last weather we fetched.
type WeatherReading struct {
	City  string    `json:"city"`
	TempC float64   `json:"temp_c"`
	Code  int       `json:"code"`
	IsDay bool      `json:"is_day"`
	At    time.Time `json:"at"`
}

// State is data Tickr remembers that are not settings.
type State struct {
	PomodoroDate  string          `json:"pomodoro_date"` // YYYY-MM-DD the count belongs to
	PomodoroToday int             `json:"pomodoro_today"`
	Weather       *WeatherReading `json:"weather,omitempty"`
}

// StatePath is the state file location.
func StatePath() string { return filepath.Join(StateDir(), "state.json") }

// LoadState reads the state file; problems give an empty state. A damaged
// file is kept as state.json.bad (see BadName) instead of being lost.
func LoadState(path string) State {
	var s State
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	if json.Unmarshal(data, &s) != nil {
		_ = os.Rename(path, BadName(path))
		return State{}
	}
	return s
}

// SaveState writes the state atomically.
func SaveState(path string, s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, append(data, '\n'))
}
