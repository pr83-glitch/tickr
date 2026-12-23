// Package install puts the tickr executable in a folder on PATH, removes it
// again and updates it from a local release folder. It never uses sudo and
// never edits shell config files.
package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"tickr/internal/config"
)

// Name is the program's name.
const Name = "tickr"

// ExeName is the executable's file name ("tickr.exe" on Windows).
var ExeName = exeName(runtime.GOOS)

func exeName(goos string) string {
	if goos == "windows" {
		return Name + ".exe"
	}
	return Name
}

// ErrCancelled is returned when the user says no.
var ErrCancelled = errors.New("cancelled, nothing was changed")

// Options for Install, Uninstall and Update.
type Options struct {
	Version string
	BinDir  string // --bin-dir; empty = ask, suggesting ~/.local/bin
	Yes     bool   // --yes: no questions, safe choices
	NoColor bool
	Exe     string // the running executable; empty = os.Executable()
	// ReleaseDir is where Update looks for newer releases.
	ReleaseDir string

	In       io.Reader
	Out      io.Writer
	runNewer func(exe string, args ...string) error // tests replace this
}

// Receipt records where Tickr was installed.
type Receipt struct {
	Path        string    `json:"path"`
	Version     string    `json:"version"`
	InstalledAt time.Time `json:"installed_at"`
	Backup      string    `json:"backup,omitempty"`
}

// ReceiptPath is $XDG_STATE_HOME/tickr/install.json.
func ReceiptPath() string { return filepath.Join(config.StateDir(), "install.json") }

// BackupDir is $XDG_STATE_HOME/tickr/backups.
func BackupDir() string { return filepath.Join(config.StateDir(), "backups") }

// ReadReceipt loads the install receipt, if any.
func ReadReceipt() (Receipt, bool) {
	var r Receipt
	b, err := os.ReadFile(ReceiptPath())
	if err != nil || json.Unmarshal(b, &r) != nil || r.Path == "" {
		return Receipt{}, false
	}
	return r, true
}

func (o *Options) defaults() {
	if o.In == nil {
		o.In = os.Stdin
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	if o.Exe == "" {
		if p, err := os.Executable(); err == nil {
			o.Exe = p
		}
	}
	if p, err := filepath.EvalSymlinks(o.Exe); err == nil {
		o.Exe = p
	}
}

// DefaultBinDir is ~/.local/bin.
func DefaultBinDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin")
}

// tilde shortens paths under $HOME for display.
func tilde(p string) string {
	home, _ := os.UserHomeDir()
	if home != "" && (p == home || strings.HasPrefix(p, home+string(os.PathSeparator))) {
		return "~" + p[len(home):]
	}
	return p
}

func expand(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~"+string(os.PathSeparator)) {
		home, _ := os.UserHomeDir()
		p = filepath.Join(home, p[1:])
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return p
}

// Install copies the running executable into the chosen folder.
func Install(o Options) error {
	o.defaults()
	c := newConsole(o.In, o.Out, o.NoColor)
	c.logo(o.Version)

	dir := DefaultBinDir()
	if o.BinDir != "" {
		dir = binDir(o.BinDir)
	}
	if !o.Yes && o.BinDir == "" {
		c.say("Tickr will be installed to:")
		c.say("  %s", c.bold(tilde(filepath.Join(dir, ExeName))))
		c.say("")
		fmt.Fprintf(c.out, "%s %s ", "Install here?", c.dim("[Enter/y = yes · c = choose another folder · n/Esc = cancel]"))
	ask:
		for {
			switch c.readKey() {
			case keyEnter, 'y', 'Y':
				fmt.Fprintln(c.out, "yes")
				break ask
			case 'c', 'C':
				fmt.Fprintln(c.out, "choose")
				p, ok := c.line("Folder to install into: ")
				if !ok || p == "" {
					return ErrCancelled
				}
				dir = binDir(p)
				break ask
			case 'n', 'N', keyEsc, 'q':
				fmt.Fprintln(c.out, "no")
				return ErrCancelled
			}
		}
	}
	target := filepath.Join(dir, ExeName)

	if o.Exe == "" {
		return errors.New("could not find the running tickr executable")
	}
	if same(o.Exe, target) {
		c.say("%s This copy is already installed at %s.", c.good("✓"), tilde(target))
		return nil
	}

	// Folder: create it (after asking) and check we can write to it.
	if st, err := os.Stat(dir); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cannot check %s: %w", tilde(dir), err)
		}
		if !o.Yes && !c.yesNo(fmt.Sprintf("The folder %s does not exist. Create it?", tilde(dir))) {
			return ErrCancelled
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("cannot create %s: %w", tilde(dir), err)
		}
	} else if !st.IsDir() {
		return fmt.Errorf("%s is not a folder", tilde(dir))
	}
	if err := writable(dir); err != nil {
		return fmt.Errorf("you cannot write to %s (%v). Pick a folder you own, such as ~/.local/bin. Tickr never uses sudo", tilde(dir), err)
	}

	// Existing file: ask, then back it up.
	backup := ""
	if st, err := os.Lstat(target); err == nil {
		if st.IsDir() {
			return fmt.Errorf("%s is a folder, not a file; nothing was changed", tilde(target))
		}
		old := versionOf(target)
		desc := "an existing tickr"
		if old != "" {
			desc = "tickr " + old
		}
		if !o.Yes && !c.yesNo(fmt.Sprintf("Replace %s at %s with %s?", desc, tilde(target), o.Version)) {
			return ErrCancelled
		}
		if st.Mode().IsRegular() {
			b, err := backupFile(target, old)
			if err != nil {
				return fmt.Errorf("could not back up the old tickr, nothing was changed: %w", err)
			}
			backup = b
			c.say("  Old version backed up to %s", tilde(backup))
		}
	}

	if err := copyExe(c, o.Exe, target); err != nil {
		return err
	}
	r := Receipt{Path: target, Version: o.Version, InstalledAt: time.Now(), Backup: backup}
	if b, err := json.MarshalIndent(r, "", "  "); err == nil {
		if err := config.WriteAtomic(ReceiptPath(), append(b, '\n')); err != nil {
			c.say("%s Could not save the install record: %v", c.warn("!"), err)
		}
	}

	c.say("%s Installed %s %s", c.good("✓"), c.bold("tickr "+o.Version), "to "+tilde(target))
	if !onPath(dir) {
		c.say("")
		c.say("%s %s is not in your PATH, so typing %s will not find it yet.", c.warn("!"), tilde(dir), c.bold("tickr"))
		c.say("  Tickr does not change your shell settings. To add the folder yourself:")
		if runtime.GOOS == "windows" {
			c.say("    open Start, search for \"environment variables\", and add this to Path:")
			c.say("    %s", c.bold(dir))
		} else {
			c.say("    fish:      %s", c.bold("fish_add_path "+tilde(dir)))
			c.say("    bash/zsh:  add %s to ~/.bashrc or ~/.zshrc", c.bold(`export PATH="`+dirForShell(dir)+`:$PATH"`))
		}
		c.say("  Until then run it as %s", c.bold(target))
	} else {
		c.say("  Start it with: %s", c.bold("tickr"))
	}
	c.say("  Remove it any time with: %s", c.bold("tickr --uninstall"))
	return nil
}

// binDir expands a typed folder. ".../tickr" is accepted too (people often
// type the file path) unless it is a folder.
func binDir(p string) string {
	dir := expand(p)
	if b := filepath.Base(dir); b == Name || b == ExeName {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			dir = filepath.Dir(dir)
		}
	}
	return dir
}

func dirForShell(dir string) string {
	t := tilde(dir)
	if strings.HasPrefix(t, "~") {
		return "$HOME" + t[1:]
	}
	return dir
}

// Uninstall removes the installed executable and, if asked, the settings.
func Uninstall(o Options) error {
	o.defaults()
	c := newConsole(o.In, o.Out, o.NoColor)
	c.logo(o.Version)

	// Which file to remove: --bin-dir (what the user asked for), else the
	// install record, else the tickr found on PATH.
	receipt, hasReceipt := ReadReceipt()
	target := ""
	switch {
	case o.BinDir != "":
		target = filepath.Join(binDir(o.BinDir), ExeName)
	case hasReceipt:
		target = receipt.Path
	default:
		if p, err := exec.LookPath(Name); err == nil {
			target, _ = filepath.Abs(p)
		}
	}
	exeThere := false
	if target != "" {
		if st, err := os.Lstat(target); err == nil && !st.IsDir() {
			exeThere = true
		}
	}
	// Never delete a file that does not say it is Tickr (another program
	// may be called tickr too).
	if exeThere && versionOf(target) == "" {
		return fmt.Errorf("%s does not look like Tickr (it did not answer \"tickr --version\"), so it was not removed. Delete it yourself if you are sure", tilde(target))
	}
	// The record is stale (or describes this file): drop it with the file.
	dropReceipt := func() {
		if hasReceipt {
			if _, err := os.Lstat(receipt.Path); err != nil || same(receipt.Path, target) || receipt.Path == target {
				_ = os.Remove(ReceiptPath())
			}
		}
	}

	dataDirs := []string{config.ConfigDir(), config.StateDir()}
	if !exeThere {
		c.say("No installed tickr executable was found.")
		if o.Yes {
			dropReceipt()
			return nil
		}
	} else {
		c.say("Installed executable: %s", c.bold(tilde(target)))
	}
	c.say("Settings and data:    %s", c.bold(tilde(dataDirs[0])+", "+tilde(dataDirs[1])))
	c.say("                      %s", c.dim("(the data folder also holds backups of replaced versions)"))
	if n := customFonts(); n > 0 {
		c.say("                      %s", c.dim(fmt.Sprintf("(the settings folder also holds your custom fonts: %d)", n)))
	}
	c.say("")

	deleteData := false
	if !o.Yes {
		c.say("  %s Remove Tickr, keep settings %s", c.accent("1"), c.dim("(Enter)"))
		c.say("  %s Remove Tickr and delete settings", c.accent("2"))
		c.say("  %s Cancel %s", c.accent("3"), c.dim("(Esc)"))
		fmt.Fprint(c.out, "Choose 1, 2 or 3: ")
	menu:
		for {
			switch c.readKey() {
			case keyEnter, '1':
				fmt.Fprintln(c.out, "1")
				break menu
			case '2':
				fmt.Fprintln(c.out, "2")
				s, ok := c.line("Type " + c.bad("DELETE") + " to delete your settings, or anything else to cancel: ")
				if !ok || s != "DELETE" {
					return ErrCancelled
				}
				deleteData = true
				break menu
			case '3', keyEsc, 'n', 'N', 'q':
				fmt.Fprintln(c.out, "3")
				return ErrCancelled
			}
		}
	}

	if exeThere {
		dropReceipt() // checked before the file is gone
		if err := removeExe(target); err != nil {
			return fmt.Errorf("could not remove %s: %w", tilde(target), err)
		}
		c.say("%s Removed %s", c.good("✓"), tilde(target))
	} else {
		dropReceipt()
	}

	if deleteData {
		safe, err := safetyBackup()
		if err != nil {
			return fmt.Errorf("could not make a safety backup, settings were kept: %w", err)
		}
		if safe != "" {
			c.say("  Safety copy of your settings and custom fonts: %s", tilde(safe))
		}
		for _, d := range dataDirs {
			if err := os.RemoveAll(d); err != nil {
				return fmt.Errorf("could not delete %s: %w", tilde(d), err)
			}
		}
		c.say("%s Deleted settings and data (including backups of old versions)", c.good("✓"))
	} else {
		c.say("  Settings kept in %s", tilde(dataDirs[0]))
	}
	return nil
}

// Update installs the newest release found in ReleaseDir over the installed
// copy, after asking.
func Update(o Options) error {
	o.defaults()
	c := newConsole(o.In, o.Out, o.NoColor)
	c.logo(o.Version)
	if o.ReleaseDir == "" {
		return errors.New("no release folder is known. Set TICKR_RELEASE_DIR to the folder that holds the unpacked tickr-x.y.z-* releases")
	}
	newest, ver, err := Newest(expand(o.ReleaseDir))
	if err != nil {
		return err
	}
	if CompareVersions(ver, o.Version) <= 0 {
		c.say("%s You have the newest version (%s).", c.good("✓"), o.Version)
		return nil
	}
	// Into the installed copy's folder; without an install record, the
	// normal install folder (not wherever this copy happens to run from).
	dir := DefaultBinDir()
	if r, ok := ReadReceipt(); ok {
		dir = filepath.Dir(r.Path)
	}
	if o.BinDir != "" {
		dir = binDir(o.BinDir)
	}
	c.say("Update found: %s → %s", o.Version, c.bold(ver))
	c.say("  from %s", tilde(newest))
	c.say("  into %s", tilde(filepath.Join(dir, ExeName)))
	if !o.Yes && !c.yesNo("Update now?") {
		return ErrCancelled
	}
	run := o.runNewer
	if run == nil {
		run = func(exe string, args ...string) error {
			cmd := exec.Command(exe, args...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, o.Out, os.Stderr
			return cmd.Run()
		}
	}
	args := []string{"--install", "--yes", "--bin-dir", dir}
	if o.NoColor {
		args = append(args, "--no-color")
	}
	return run(newest, args...)
}

// --- helpers -------------------------------------------------------------------

func same(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".tickr-write-test-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

func onPath(dir string) bool {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == "" {
			continue
		}
		a, b := filepath.Clean(expand(p)), filepath.Clean(dir)
		if a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b) {
			return true
		}
	}
	return false
}

// versionOf runs "<exe> --version" and returns the version, or "".
func versionOf(exe string) string {
	cmd := exec.Command(exe, "--version")
	done := make(chan struct{})
	var out []byte
	go func() {
		out, _ = cmd.Output()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
		return ""
	}
	s := strings.TrimSpace(string(out))
	if v, ok := strings.CutPrefix(s, "tickr "); ok && !strings.ContainsAny(v, " \n") {
		return v
	}
	return ""
}

func backupFile(path, ver string) (string, error) {
	if err := os.MkdirAll(BackupDir(), 0o755); err != nil {
		return "", err
	}
	if ver == "" {
		ver = "unknown"
	}
	dst := filepath.Join(BackupDir(), fmt.Sprintf("tickr-%s-%s", ver, time.Now().Format("20060102-150405")))
	dst += filepath.Ext(ExeName)
	return dst, copyFile(path, dst, 0o755, nil)
}

// removeExe deletes an executable. Windows does not delete a program that is
// running (such as "tickr --uninstall" itself) but does let it be moved, so
// there it is moved to the temporary folder instead.
func removeExe(path string) error {
	err := os.Remove(path)
	if err == nil || runtime.GOOS != "windows" {
		return err
	}
	old := filepath.Join(os.TempDir(), fmt.Sprintf("tickr-old-%d.exe", time.Now().UnixNano()))
	if os.Rename(path, old) == nil {
		return nil
	}
	return err
}

// customFonts counts the files in the settings folder's fonts folder.
func customFonts() int {
	n := 0
	entries, _ := os.ReadDir(filepath.Join(config.ConfigDir(), "fonts"))
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

// safetyBackup copies everything in the settings folder (config.toml, custom
// fonts, ...) and state.json before they are deleted. The copy goes next to
// the state folder (which is about to be removed). Any file that cannot be
// copied is an error, so nothing is deleted without a copy.
func safetyBackup() (string, error) {
	dst := filepath.Join(filepath.Dir(config.StateDir()), "tickr-settings-backup-"+time.Now().Format("20060102-150405"))
	copied := false
	add := func(src, rel string) error {
		st, err := os.Stat(src)
		if errors.Is(err, os.ErrNotExist) {
			return nil // missing, or a link to nothing
		}
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return nil // deleting a linked folder only removes the link
		}
		to := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		copied = true
		return copyFile(src, to, 0o644, nil)
	}
	if root, err := filepath.EvalSymlinks(config.ConfigDir()); err == nil {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			return add(p, rel)
		})
		if err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := add(config.StatePath(), filepath.Base(config.StatePath())); err != nil {
		return "", err
	}
	if !copied {
		return "", nil
	}
	return dst, nil
}

// copyExe copies src to dst through a new, uniquely named temporary file in
// the same folder, so a half-written file never replaces a working one and an
// existing file (or link) is never written through.
func copyExe(c *console, src, dst string) error {
	f, err := os.CreateTemp(filepath.Dir(dst), "."+Name+"-new-*")
	if err != nil {
		return fmt.Errorf("copy failed, nothing was changed: %w", err)
	}
	tmp := f.Name()
	f.Close()
	err = copyFile(src, tmp, 0o755, func(done, total int64) { c.progress("Installing", done, total) })
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("copy failed, nothing was changed: %w", err)
	}
	if runtime.GOOS == "windows" {
		if _, err := os.Lstat(dst); err == nil {
			if err := removeExe(dst); err != nil {
				_ = os.Remove(tmp)
				return fmt.Errorf("could not replace %s: %w", tilde(dst), err)
			}
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("could not put the new file in place, nothing was changed: %w", err)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode, progress func(done, total int64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	total := st.Size()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				return werr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return rerr
		}
	}
	if progress != nil && total == 0 {
		progress(0, 0)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}
