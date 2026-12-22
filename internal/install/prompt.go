package install

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"
)

// Key values returned by readKey.
const (
	keyEnter = '\r'
	keyEsc   = 0x1b
)

// console handles questions and coloured output.
type console struct {
	in    *bufio.Reader
	inF   *os.File // set when input is a real terminal
	out   io.Writer
	color bool
	tty   bool // output is a terminal: the progress bar redraws in place
	last  int  // last drawn bar length
}

func newConsole(in io.Reader, out io.Writer, noColor bool) *console {
	c := &console{in: bufio.NewReader(in), out: out}
	if f, ok := in.(*os.File); ok && term.IsTerminal(f.Fd()) {
		c.inF = f
	}
	if f, ok := out.(*os.File); ok && term.IsTerminal(f.Fd()) {
		c.tty = true
		c.color = !noColor && os.Getenv("NO_COLOR") == ""
	}
	c.last = -1
	return c
}

func (c *console) paint(code, s string) string {
	if !c.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (c *console) bold(s string) string   { return c.paint("1", s) }
func (c *console) accent(s string) string { return c.paint("1;34", s) }
func (c *console) dim(s string) string    { return c.paint("2", s) }
func (c *console) good(s string) string   { return c.paint("32", s) }
func (c *console) warn(s string) string   { return c.paint("33", s) }
func (c *console) bad(s string) string    { return c.paint("31", s) }

func (c *console) say(format string, a ...any) { fmt.Fprintf(c.out, format+"\n", a...) }

// readKey reads one key press. On a terminal it does not wait for Enter;
// otherwise it reads a line and returns its first character (Enter for an
// empty line). io.EOF counts as Esc so a closed input never says yes.
func (c *console) readKey() rune {
	if c.inF != nil {
		if st, err := term.MakeRaw(c.inF.Fd()); err == nil {
			defer term.Restore(c.inF.Fd(), st) //nolint:errcheck
			b, err := c.in.ReadByte()
			if err != nil {
				return keyEsc
			}
			// Drop the rest of an escape sequence (arrow keys and so on).
			for c.in.Buffered() > 0 {
				_, _ = c.in.ReadByte()
			}
			switch b {
			case '\r', '\n':
				return keyEnter
			case 3, 4: // Ctrl+C, Ctrl+D
				return keyEsc
			}
			return rune(b)
		}
	}
	line, err := c.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		if err != nil {
			return keyEsc
		}
		return keyEnter
	}
	return []rune(strings.ToLower(line))[0]
}

// yesNo asks a question. Enter or y = yes, n or Esc = no. Deleting settings
// never uses this: it asks the user to type DELETE instead.
func (c *console) yesNo(q string) bool {
	fmt.Fprintf(c.out, "%s %s ", q, c.dim("[Y/n]"))
	for {
		switch k := c.readKey(); k {
		case keyEnter, 'y', 'Y':
			fmt.Fprintln(c.out, "yes")
			return true
		case 'n', 'N', keyEsc, 'q':
			fmt.Fprintln(c.out, "no")
			return false
		}
	}
}

// line reads a typed line (normal, not raw).
func (c *console) line(prompt string) (string, bool) {
	fmt.Fprint(c.out, prompt)
	s, err := c.in.ReadString('\n')
	if err != nil && s == "" {
		fmt.Fprintln(c.out)
		return "", false
	}
	return strings.TrimSpace(s), true
}

// progress draws a solid-square progress bar on one line.
func (c *console) progress(label string, done, total int64) {
	const width = 24
	f := 1.0
	if total > 0 {
		f = float64(done) / float64(total)
	}
	n := int(f*width + 0.5)
	finished := done >= total
	if (!c.tty && !finished) || (n == c.last && !finished) {
		return
	}
	c.last = n
	bar := c.accent(strings.Repeat("■", n)) + c.dim(strings.Repeat("■", width-n))
	if !c.color {
		bar = strings.Repeat("■", n) + strings.Repeat("□", width-n)
	}
	fmt.Fprintf(c.out, "\r  %s %s %3d%%", label, bar, int(f*100+0.5))
	if finished {
		fmt.Fprintln(c.out)
		c.last = -1
	}
}

func (c *console) logo(version string) {
	c.say("")
	c.say("  %s  %s %s", c.accent("◷"), c.bold("Tickr"), c.dim(version))
	c.say("     %s", c.dim("terminal clock · timer · pomodoro · system timer"))
	c.say("")
}
