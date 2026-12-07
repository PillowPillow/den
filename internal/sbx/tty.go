package sbx

import (
	"io"
	"os"

	"golang.org/x/term"
)

// terminalReset turns off what a TUI in the VM (Claude Code) may have enabled
// on the user's terminal and could not turn off when sbx was killed under it
// (an sbx update ends running sessions): mouse reporting in every encoding
// (1000, 1002, 1003, 1005, 1006, 1015), focus events (1004) and bracketed paste
// (2004), and it shows the cursor again (25). Without it, every mouse move
// prints `35;51;30M…` at the prompt until the pane is closed.
//
// Each reset is idempotent, so it is written after every attach, a clean exit
// included. Two resets are left out on purpose: `?1049l` restores the saved
// cursor even outside the alternate screen, which moves the prompt, and
// `CSI < u` pops one kitty-keyboard entry whoever pushed it, the user's shell
// included. zle enables bracketed paste again at its next prompt.
const terminalReset = "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1005l\x1b[?1006l\x1b[?1015l\x1b[?1004l\x1b[?2004l\x1b[?25h"

// keyboardReset zeroes the flags of the top kitty-keyboard entry (`CSI = 0 u`,
// no pop) and puts xterm's modifyOtherKeys back to its default (`CSI > 4 m`).
// It is written only after a failed attach: after a clean exit the TUI has
// popped its own entry, and the top one may be the user's shell's.
const keyboardReset = "\x1b[=0u\x1b[>4m"

// resetSequence is what Attach writes to a terminal stdout once sbx returns.
func resetSequence(childFailed bool) string {
	if childFailed {
		return terminalReset + keyboardReset
	}
	return terminalReset
}

// terminal is the host side of an attach. Exec.tty is nil in production, which
// means the process's own stdin and stdout; tests set a recorder so that the
// suite never touches the developer's terminal.
type terminal interface {
	// save records the input termios; the returned func puts it back.
	save() (restore func())
	reset(childFailed bool)
	// discardInput drops what the terminal sent and nobody read: mouse reports
	// queued between sbx's death and the reset.
	discardInput()
}

type hostTerminal struct{ in, out *os.File }

func (h hostTerminal) save() func() {
	fd := int(h.in.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return func() {}
	}
	return func() { _ = term.Restore(fd, state) }
}

func (h hostTerminal) reset(childFailed bool) {
	restoreTerminal(h.out, term.IsTerminal(int(h.out.Fd())), childFailed)
}

func (h hostTerminal) discardInput() {
	if fd := int(h.in.Fd()); term.IsTerminal(fd) {
		_ = flushInput(fd)
	}
}

// restoreTerminal writes the reset to w when w is a terminal: a redirected
// stdout must not receive escape sequences.
func restoreTerminal(w io.Writer, isTerminal, childFailed bool) {
	if !isTerminal {
		return
	}
	_, _ = io.WriteString(w, resetSequence(childFailed))
}
