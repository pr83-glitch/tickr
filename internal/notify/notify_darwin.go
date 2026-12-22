//go:build darwin

package notify

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

func detachCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func (n *Notifier) notifyPlatform(title, body string, _ bool) {
	path, err := exec.LookPath("osascript")
	if err != nil {
		return
	}
	script := fmt.Sprintf(`display notification "%s" with title "%s"`,
		escapeAppleScript(body), escapeAppleScript(title))
	go func() { _ = runDetached(path, "-e", script) }()
}

func playPlatform(chimePath string) bool {
	if bin, err := exec.LookPath("afplay"); err == nil {
		return runDetached(bin, chimePath) == nil
	}
	return false
}
