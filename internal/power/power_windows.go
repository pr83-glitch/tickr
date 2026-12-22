//go:build windows

package power

import (
	"os/exec"
	"syscall"
)

// Command returns the Windows command for a system action.
func Command(a Action) []string {
	switch a {
	case Shutdown:
		return []string{"shutdown", "/s", "/t", "0"}
	case Reboot:
		return []string{"shutdown", "/r", "/t", "0"}
	case Suspend:
		return []string{"rundll32.exe", "powrprof.dll,SetSuspendState", "0,1,0"}
	case Hibernate:
		return []string{"shutdown", "/h"}
	case Logout:
		return []string{"shutdown", "/l"}
	}
	return nil
}

func validateAction(Action) error { return nil }

func detachCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// Available lists the actions supported on Windows.
func Available() []Action { return All }

// CanHibernate reports true on Windows (shutdown /h).
func CanHibernate() bool { return true }
