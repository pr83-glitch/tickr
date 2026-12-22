//go:build !darwin && !windows

package notify

import (
	"os/exec"
	"syscall"
)

func detachCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func (n *Notifier) notifyPlatform(title, body string, critical bool) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		n.mu.Lock()
		warn := !n.warnedMiss
		n.warnedMiss = true
		n.mu.Unlock()
		if warn && n.OnMissing != nil {
			n.OnMissing("notify-send not found; desktop notifications are off")
		}
		return
	}
	args := []string{"-a", "Tickr", "-i", "alarm-symbolic"}
	if critical {
		args = append(args, "-u", "critical")
	}
	args = append(args, "--", title, body)
	go func() { _ = runDetached(path, args...) }()
}

func playPlatform(chimePath string) bool {
	for _, p := range []string{"pw-play", "paplay"} {
		if bin, err := exec.LookPath(p); err == nil {
			if runDetached(bin, chimePath) == nil {
				return true
			}
		}
	}
	return false
}
