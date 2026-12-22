// Package power runs system actions (shutdown, reboot, ...) using the
// platform's native commands. In fake mode nothing is run.
package power

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Action is a system action.
type Action int

const (
	Logout Action = iota
	Suspend
	Reboot
	Shutdown
	Hibernate
)

// All actions in display order.
var All = []Action{Logout, Suspend, Reboot, Shutdown, Hibernate}

// Number is the action's key on the System tab. It is fixed per action, so a
// key never means something else when an action is unavailable.
func (a Action) Number() int { return int(a) + 1 }

func (a Action) String() string {
	return [...]string{"Log out", "Suspend", "Reboot", "Shutdown", "Hibernate"}[a]
}

// Verb is used in sentences: "Shut down at 23:30?"
func (a Action) Verb() string {
	return [...]string{"Log out", "Suspend", "Reboot", "Shut down", "Hibernate"}[a]
}

// Gerund: "Shutting down in 60 s".
func (a Action) Gerund() string {
	return [...]string{"Logging out", "Suspending", "Rebooting", "Shutting down", "Hibernating"}[a]
}

// Runner runs actions. Set Fake to never run anything.
type Runner struct {
	Fake bool
	// Exec runs a command; replaceable in tests.
	Exec func(name string, args ...string) error
	// Log receives fake-mode messages.
	Log func(string)
}

// Run performs the action (or pretends to in fake mode).
func (r *Runner) Run(a Action) error {
	cmd := Command(a)
	if len(cmd) == 0 {
		return fmt.Errorf("unknown action")
	}
	if r.Fake {
		if r.Log != nil {
			r.Log("FAKE: would run " + strings.Join(cmd, " "))
		}
		return nil
	}
	if err := validateAction(a); err != nil {
		return err
	}
	ex := r.Exec
	if ex == nil {
		ex = runCmd
	}
	return ex(cmd[0], cmd[1:]...)
}

// actionTimeout bounds how long a power command may run so a stuck call cannot
// hang forever.
const actionTimeout = 15 * time.Second

func runCmd(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	defer cancel()
	var stderr bytes.Buffer
	c := exec.CommandContext(ctx, name, args...)
	c.Stderr = &stderr
	detachCmd(c)
	c.WaitDelay = 2 * time.Second
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s: %s", strings.Join(append([]string{name}, args...), " "), msg)
	}
	return nil
}
