package sbx

import "io"

// terminalReset turns off what a TUI in the VM (Claude Code) may have enabled
// on the user's terminal and could not turn off when sbx was killed under it
// (an sbx update ends running sessions): mouse reporting in every encoding
// (1000, 1002, 1003, 1006, 1015), focus events (1004) and bracketed paste
// (2004), and it shows the cursor again (25). Without it, every mouse move
// prints `35;51;30M…` at the prompt until the pane is closed.
//
// Each reset is idempotent, so it is written after every attach, a clean exit
// included. Two resets are left out on purpose: `?1049l` restores the saved
// cursor even outside the alternate screen, which moves the prompt, and
// `CSI < u` pops one kitty-keyboard entry whoever pushed it, the user's shell
// included. zle enables bracketed paste again at its next prompt.
const terminalReset = "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1015l\x1b[?1004l\x1b[?2004l\x1b[?25h"

// restoreTerminal writes terminalReset to w when w is a terminal: a redirected
// stdout must not receive escape sequences.
func restoreTerminal(w io.Writer, isTerminal bool) {
	if !isTerminal {
		return
	}
	_, _ = io.WriteString(w, terminalReset)
}
