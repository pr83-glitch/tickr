package install

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tickr/internal/config"
)

func TestDeleteSettingsKeepsACopyOfFonts(t *testing.T) {
	sandbox(t)
	font := filepath.Join(config.ConfigDir(), "fonts", "mine.ttf")
	os.MkdirAll(filepath.Dir(font), 0o755)
	os.WriteFile(font, []byte("font data"), 0o644)
	config.Save(config.Path(), config.Default())
	config.SaveState(config.StatePath(), config.State{PomodoroToday: 1})
	run := func() (string, error) {
		var out bytes.Buffer
		err := Uninstall(Options{BinDir: t.TempDir(), In: strings.NewReader("2\nDELETE\n"), Out: &out})
		return out.String(), err
	}
	// A file that cannot be copied stops the delete.
	if os.Geteuid() != 0 {
		os.Chmod(font, 0)
		if _, err := run(); err == nil {
			t.Fatal("deleted without a full copy")
		}
		os.Chmod(font, 0o644)
		if _, err := os.Stat(font); err != nil {
			t.Fatal("font is gone")
		}
	}
	out, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "custom fonts: 1") {
		t.Fatal("the fonts are not mentioned:\n" + out)
	}
	if _, err := os.Stat(font); err == nil {
		t.Fatal("settings not deleted")
	}
	for _, f := range []string{"config.toml", "state.json", "fonts/mine.ttf"} {
		m, _ := filepath.Glob(filepath.Join(filepath.Dir(config.StateDir()), "tickr-settings-backup-*", f))
		if len(m) == 0 {
			t.Error("no copy of " + f)
		}
	}
}

func TestSystemNames(t *testing.T) {
	if exeName("windows") != "tickr.exe" || exeName("linux") != "tickr" || exeName("darwin") != "tickr" {
		t.Fatal("exe name")
	}
	if !osMatches("macos", "darwin") || !osMatches("windows", "windows") || osMatches("macos", "linux") {
		t.Fatal("system name")
	}
}
