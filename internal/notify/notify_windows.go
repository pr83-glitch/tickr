//go:build windows

package notify

import (
	"os/exec"
	"strings"
	"syscall"
)

func detachCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func (n *Notifier) notifyPlatform(title, body string, _ bool) {
	ps, err := exec.LookPath("powershell")
	if err != nil {
		return
	}
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	script := `Add-Type -AssemblyName System.Windows.Forms; ` +
		`$n = New-Object System.Windows.Forms.NotifyIcon; ` +
		`$n.Icon = [System.Drawing.SystemIcons]::Information; ` +
		`$n.Visible = $true; ` +
		`$n.ShowBalloonTip(5000, '` + esc(title) + `', '` + esc(body) + `', [System.Windows.Forms.ToolTipIcon]::Info); ` +
		`Start-Sleep -Seconds 6; $n.Dispose()`
	go func() { _ = runDetached(ps, "-NoProfile", "-WindowStyle", "Hidden", "-Command", script) }()
}

func playPlatform(chimePath string) bool {
	ps, err := exec.LookPath("powershell")
	if err != nil {
		return false
	}
	esc := strings.ReplaceAll(chimePath, "'", "''")
	script := `(New-Object Media.SoundPlayer '` + esc + `').PlaySync()`
	return runDetached(ps, "-NoProfile", "-WindowStyle", "Hidden", "-Command", script) == nil
}
