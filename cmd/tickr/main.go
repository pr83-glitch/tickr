// Command tickr is a mouse- and keyboard-friendly terminal clock with timer,
// pomodoro and a system timer.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"

	"tickr/internal/app"
	"tickr/internal/bigtext"
	"tickr/internal/config"
	"tickr/internal/countdown"
	"tickr/internal/install"
)

// version is set by the Makefile: -ldflags "-X main.version=..."
var version = "0.4.3"

// releaseDir is where --update looks for new releases. The Makefile sets it
// to the project's Release folder; TICKR_RELEASE_DIR overrides it.
var releaseDir = ""

func main() {
	fs := flag.NewFlagSet("tickr", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `tickr %s — a terminal clock with timer, pomodoro and system timer

Usage:
  tickr                  open the app
  tickr --zen            start in zen mode
  tickr --tab timer      open on a tab: clock | system | pomodoro | timer
  tickr --timer 25m      open the Timer tab and start a countdown (90, 1:30, 1h20m)
  tickr --list-fonts     print usable font names and exit
                         (custom .ttf/.otf fonts go in ~/.config/tickr/fonts)
  tickr --fake-power     testing: never run real power actions
  tickr -v, --version    print the version
  tickr -h, --help       show this help

Install:
  tickr --install        copy tickr into ~/.local/bin (asks first)
      --bin-dir DIR      install into DIR instead
      --yes, -y          no questions (for scripts)
  tickr --uninstall      remove tickr; choose to keep or delete settings
      --yes, -y          remove only the executable, keep settings
  tickr -u, --update     install the newest release from the release folder
  --no-color             no colours in install messages (or set NO_COLOR)

Press ? inside the app for all keys.
`, version)
	}
	zen := fs.Bool("zen", false, "start in zen mode")
	tab := fs.String("tab", "", "open on a tab")
	tmr := fs.String("timer", "", "start a timer")
	list := fs.Bool("list-fonts", false, "list fonts")
	fake := fs.Bool("fake-power", false, "fake power actions")
	var ver, upd, yes bool
	fs.BoolVar(&ver, "version", false, "print version")
	fs.BoolVar(&ver, "v", false, "print version")
	fs.BoolVar(&upd, "update", false, "update")
	fs.BoolVar(&upd, "u", false, "update")
	fs.BoolVar(&yes, "yes", false, "no questions")
	fs.BoolVar(&yes, "y", false, "no questions")
	inst := fs.Bool("install", false, "install")
	uninst := fs.Bool("uninstall", false, "uninstall")
	binDir := fs.String("bin-dir", "", "install folder")
	noColor := fs.Bool("no-color", false, "no colours")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(2)
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "tickr: unexpected argument", fs.Arg(0), "(see tickr --help)")
		os.Exit(2)
	}
	if ver {
		fmt.Println("tickr " + version)
		return
	}
	if *inst || *uninst || upd {
		io := install.Options{Version: version, BinDir: *binDir, Yes: yes, NoColor: *noColor, ReleaseDir: releaseDir}
		if d := os.Getenv("TICKR_RELEASE_DIR"); d != "" {
			io.ReleaseDir = d
		}
		var err error
		switch {
		case *inst && *uninst, *inst && upd, *uninst && upd:
			fmt.Fprintln(os.Stderr, "tickr: use only one of --install, --uninstall and --update")
			os.Exit(2)
		case *inst:
			err = install.Install(io)
		case *uninst:
			err = install.Uninstall(io)
		default:
			err = install.Update(io)
		}
		if errors.Is(err, install.ErrCancelled) {
			fmt.Println("Cancelled. Nothing was changed.")
			os.Exit(1)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "tickr:", err)
			os.Exit(1)
		}
		return
	}
	bigtext.SetCustomDir(config.FontsDir())
	if *list {
		for _, f := range bigtext.ListFonts() {
			if bigtext.IsCustom(f) {
				fmt.Println(f + "  (custom)")
			} else {
				fmt.Println(f)
			}
		}
		return
	}
	o := app.Options{Version: version, Zen: *zen, FakePower: *fake || os.Getenv("TICKR_FAKE_POWER") == "1"}
	if *tab != "" {
		t, ok := app.TabByName(*tab)
		if !ok {
			fmt.Fprintln(os.Stderr, "tickr: unknown tab", *tab, "(use clock, system, pomodoro or timer)")
			os.Exit(2)
		}
		o.Tab, o.TabSet = t, true
	}
	if *tmr != "" {
		d, err := countdown.ParseDuration(*tmr)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tickr: bad --timer value:", err)
			os.Exit(2)
		}
		if d > 99*time.Hour {
			fmt.Fprintln(os.Stderr, "tickr: --timer is too long (max 99 hours)")
			os.Exit(2)
		}
		o.Timer = d
	}
	if !term.IsTerminal(os.Stdout.Fd()) {
		fmt.Fprintln(os.Stderr, "tickr: interactive mode requires a terminal (see tickr --help)")
		os.Exit(1)
	}
	m := app.New(o)
	var popts []tea.ProgramOption
	if *noColor || os.Getenv("NO_COLOR") != "" {
		popts = append(popts, tea.WithColorProfile(colorprofile.ASCII))
	}
	p := tea.NewProgram(m, popts...)
	m.Attach(p)
	_, err := p.Run()
	// write settings changed in the last moments
	if serr := m.Flush(); serr != nil {
		fmt.Fprintln(os.Stderr, "tickr: could not save settings:", serr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tickr:", err)
		os.Exit(1)
	}
}
