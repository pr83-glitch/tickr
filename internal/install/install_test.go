package install

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tickr/internal/config"
)

// sandbox points HOME and the XDG folders at a temp dir and returns a fake
// "tickr" executable to install.
func sandbox(t *testing.T) (root, exe string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("PATH", "/usr/bin:/bin")
	exe = filepath.Join(root, "src", Name)
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("#!/bin/sh\necho tickr 9.9.9\n"), 0o755)
	return root, exe
}

func TestInstallYes(t *testing.T) {
	root, exe := sandbox(t)
	bin := filepath.Join(root, "bin")
	var out bytes.Buffer
	o := Options{Version: "1.0.0", BinDir: bin, Yes: true, Exe: exe, In: strings.NewReader(""), Out: &out}
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(bin, Name))
	if !strings.Contains(string(got), "9.9.9") {
		t.Fatal("executable not copied")
	}
	if !strings.Contains(out.String(), "fish_add_path") {
		t.Fatal("expected PATH help for a folder not on PATH")
	}
	r, ok := ReadReceipt()
	if !ok || r.Path != filepath.Join(bin, Name) || r.Version != "1.0.0" {
		t.Fatalf("receipt %+v", r)
	}

	// Installing again backs up the old copy.
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	r, _ = ReadReceipt()
	if r.Backup == "" {
		t.Fatal("no backup made")
	}
	if _, err := os.Stat(r.Backup); err != nil {
		t.Fatal(err)
	}
}

func TestInstallAskNo(t *testing.T) {
	root, exe := sandbox(t)
	o := Options{Version: "1.0.0", Exe: exe, In: strings.NewReader("n\n"), Out: &bytes.Buffer{}}
	if err := Install(o); err != ErrCancelled {
		t.Fatalf("want cancel, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".local", "bin", Name)); err == nil {
		t.Fatal("installed after saying no")
	}
}

func TestInstallChooseFolder(t *testing.T) {
	root, exe := sandbox(t)
	other := filepath.Join(root, "apps", Name) // typing the file path is fine
	in := "c\n" + other + "\ny\n"              // choose, path, create folder
	o := Options{Version: "1.0.0", Exe: exe, In: strings.NewReader(in), Out: &bytes.Buffer{}}
	if err := Install(o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("not installed into the chosen folder")
	}
}

func TestUninstallKeepAndDelete(t *testing.T) {
	root, exe := sandbox(t)
	bin := filepath.Join(root, "bin")
	if err := Install(Options{Version: "1.0.0", BinDir: bin, Yes: true, Exe: exe, In: strings.NewReader(""), Out: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	if err := config.Save(config.Path(), cfg); err != nil {
		t.Fatal(err)
	}

	// --yes: executable only, settings kept.
	if err := Uninstall(Options{Version: "1.0.0", Yes: true, Exe: exe, In: strings.NewReader(""), Out: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(bin, Name)); err == nil {
		t.Fatal("executable still there")
	}
	if _, err := os.Stat(config.Path()); err != nil {
		t.Fatal("settings were deleted with --yes")
	}

	// Option 2 without typing DELETE cancels.
	Install(Options{Version: "1.0.0", BinDir: bin, Yes: true, Exe: exe, In: strings.NewReader(""), Out: &bytes.Buffer{}})
	if err := Uninstall(Options{Version: "1.0.0", Exe: exe, In: strings.NewReader("2\ndelete\n"), Out: &bytes.Buffer{}}); err != ErrCancelled {
		t.Fatalf("want cancel, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(bin, Name)); err != nil {
		t.Fatal("cancel removed the executable")
	}

	// Option 2 + DELETE removes settings after a safety copy.
	if err := Uninstall(Options{Version: "1.0.0", Exe: exe, In: strings.NewReader("2\nDELETE\n"), Out: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config.ConfigDir()); err == nil {
		t.Fatal("settings not deleted")
	}
	m, _ := filepath.Glob(filepath.Join(root, "state", "tickr-settings-backup-*", "config.toml"))
	if len(m) != 1 {
		t.Fatal("no safety backup of config.toml")
	}
}

func TestNewestAndUpdate(t *testing.T) {
	root, exe := sandbox(t)
	rel := filepath.Join(root, "Release")
	for _, v := range []string{"0.9.0", "0.10.0", "0.2.0"} {
		d := filepath.Join(rel, "tickr-"+v+"-linux-"+runtime.GOARCH)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, Name), []byte("x"), 0o755)
	}
	p, v, err := Newest(rel)
	if err != nil || v != "0.10.0" || !strings.Contains(p, "0.10.0") {
		t.Fatalf("newest %q %q %v", p, v, err)
	}
	var ran []string
	o := Options{Version: "0.9.0", ReleaseDir: rel, Yes: true, Exe: exe, In: strings.NewReader(""), Out: &bytes.Buffer{},
		runNewer: func(e string, a ...string) error { ran = append([]string{e}, a...); return nil }}
	if err := Update(o); err != nil {
		t.Fatal(err)
	}
	if len(ran) == 0 || ran[0] != p || ran[1] != "--install" {
		t.Fatalf("ran %v", ran)
	}
	ran = nil
	o.Version = "0.10.0"
	if err := Update(o); err != nil || ran != nil {
		t.Fatalf("should be up to date: %v %v", err, ran)
	}
}

func TestNewestFindsX64Names(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("x64 names are for amd64 computers")
	}
	root, _ := sandbox(t)
	for _, n := range []string{"tickr-0.4.1-linux-amd64", "tickr-0.4.2-linux-x64", "tickr-0.9.0-linux-arm64"} {
		os.MkdirAll(filepath.Join(root, n), 0o755)
		os.WriteFile(filepath.Join(root, n, Name), []byte("x"), 0o755)
	}
	if p, v, err := Newest(root); err != nil || v != "0.4.2" || !strings.Contains(p, "linux-x64") {
		t.Fatalf("newest %q %q %v", p, v, err)
	}
}

func TestCompareVersions(t *testing.T) {
	if CompareVersions("0.10.0", "0.9.9") != 1 || CompareVersions("1.0.0", "1.0.0") != 0 || CompareVersions("1.0", "1.0.1") != -1 {
		t.Fatal("bad compare")
	}
}

func TestUninstallRefusesOtherProgram(t *testing.T) {
	root, _ := sandbox(t)
	bin := filepath.Join(root, "other")
	os.MkdirAll(bin, 0o755)
	other := filepath.Join(bin, Name)
	os.WriteFile(other, []byte("#!/bin/sh\necho something else\n"), 0o755)
	err := Uninstall(Options{Version: "1.0.0", BinDir: bin, Yes: true, In: strings.NewReader(""), Out: &bytes.Buffer{}})
	if err == nil {
		t.Fatal("removed a file that is not Tickr")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("other program was deleted")
	}
}

func TestUninstallBinDirBeatsReceipt(t *testing.T) {
	root, exe := sandbox(t)
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, d := range []string{a, b} {
		if err := Install(Options{Version: "1.0.0", BinDir: d, Yes: true, Exe: exe, In: strings.NewReader(""), Out: &bytes.Buffer{}}); err != nil {
			t.Fatal(err)
		}
	}
	// The record now points at b; ask for a.
	if err := Uninstall(Options{Version: "1.0.0", BinDir: a, Yes: true, Exe: exe, In: strings.NewReader(""), Out: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a, Name)); err == nil {
		t.Fatal("a not removed")
	}
	if _, err := os.Stat(filepath.Join(b, Name)); err != nil {
		t.Fatal("b removed instead")
	}
	if _, ok := ReadReceipt(); !ok {
		t.Fatal("record for b dropped")
	}
}
