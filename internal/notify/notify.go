// Package notify shows desktop notifications and plays the chime.
package notify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"tickr/assets"
)

const bgTimeout = 10 * time.Second

func runDetached(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), bgTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	detachCmd(c)
	c.WaitDelay = 2 * time.Second
	return c.Run()
}

// Notifier sends alerts. Turn them off with the fields.
type Notifier struct {
	Sound         bool
	Notifications bool
	// Bell writes the terminal bell when no sound player works.
	Bell func()

	once       sync.Once
	chimePath  string
	OnMissing  func(msg string) // called once if desktop notification tool is missing
	warnedMiss bool
	mu         sync.Mutex
}

// Notify shows a desktop notification in the background.
func (n *Notifier) Notify(title, body string, critical bool) {
	if !n.Notifications {
		return
	}
	n.notifyPlatform(title, body, critical)
}

// Chime plays the sound in the background (native player, falling back to bell).
func (n *Notifier) Chime() {
	if !n.Sound {
		return
	}
	n.play()
}

// Test plays the sound even when sound is off (for the Test button).
func (n *Notifier) Test() { n.play() }

func (n *Notifier) play() {
	n.once.Do(func() { n.chimePath = writeChime() })
	go func() {
		if n.chimePath != "" && playPlatform(n.chimePath) {
			return
		}
		if n.Bell != nil {
			n.Bell()
		}
	}()
}

// writeChime puts the embedded sound in $XDG_RUNTIME_DIR/tickr/chime.wav.
// Without XDG_RUNTIME_DIR it uses a new private temporary folder, never a
// shared fixed path in /tmp that another user could have prepared.
func writeChime() string {
	var dir string
	if base := os.Getenv("XDG_RUNTIME_DIR"); base != "" {
		dir = filepath.Join(base, "tickr")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return ""
		}
	} else {
		d, err := os.MkdirTemp("", "tickr-")
		if err != nil {
			return ""
		}
		dir = d
	}
	p := filepath.Join(dir, "chime.wav")
	if b, err := os.ReadFile(p); err == nil && len(b) == len(assets.Chime) {
		return p
	}
	if err := os.WriteFile(p, assets.Chime, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "tickr: could not write chime:", err)
		return ""
	}
	return p
}
