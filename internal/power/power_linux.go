//go:build !darwin && !windows

package power

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Command returns the program and arguments for an action.
// --no-block and --no-ask-password keep systemctl/loginctl from waiting on
// systemd jobs or opening an interactive polkit/password prompt on the TUI's TTY.
func Command(a Action) []string {
	switch a {
	case Shutdown:
		return []string{"systemctl", "--no-block", "--no-ask-password", "poweroff"}
	case Reboot:
		return []string{"systemctl", "--no-block", "--no-ask-password", "reboot"}
	case Suspend:
		return []string{"systemctl", "--no-block", "--no-ask-password", "suspend"}
	case Hibernate:
		return []string{"systemctl", "--no-block", "--no-ask-password", "hibernate"}
	case Logout:
		return []string{"loginctl", "--no-ask-password", "terminate-session", os.Getenv("XDG_SESSION_ID")}
	}
	return nil
}

func validateAction(a Action) error {
	if a == Logout && os.Getenv("XDG_SESSION_ID") == "" {
		return fmt.Errorf("no XDG_SESSION_ID, cannot log out")
	}
	return nil
}

func detachCmd(c *exec.Cmd) {
	// Run in its own session so the child has no controlling terminal (/dev/tty)
	// and stays out of the terminal's foreground process group.
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// Available lists the actions this system offers: Hibernate only if logind
// says "yes", Log out only with a session id.
func Available() []Action {
	var out []Action
	for _, a := range All {
		switch a {
		case Hibernate:
			if !CanHibernate() {
				continue
			}
		case Logout:
			if os.Getenv("XDG_SESSION_ID") == "" {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

// CanHibernate asks logind (at most 2 seconds, so a stuck D-Bus cannot
// stop Tickr from starting).
func CanHibernate() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "busctl", "call", "org.freedesktop.login1", "/org/freedesktop/login1",
		"org.freedesktop.login1.Manager", "CanHibernate").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == `s "yes"`
}
