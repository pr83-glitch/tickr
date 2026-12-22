//go:build darwin

package power

import (
	"os/exec"
	"syscall"
)

// Command returns the macOS command for a system action.
func Command(a Action) []string {
	switch a {
	case Shutdown:
		return []string{"osascript", "-e", `tell application "System Events" to shut down`}
	case Reboot:
		return []string{"osascript", "-e", `tell application "System Events" to restart`}
	case Suspend:
		return []string{"pmset", "sleepnow"}
	case Logout:
		return []string{"osascript", "-e", `tell application "System Events" to log out`}
	}
	return nil
}

func validateAction(Action) error { return nil }

func detachCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// Available lists the actions supported on macOS.
func Available() []Action {
	return []Action{Logout, Suspend, Reboot, Shutdown}
}

// CanHibernate reports false on macOS (sleep handles safe-sleep automatically).
func CanHibernate() bool { return false }
