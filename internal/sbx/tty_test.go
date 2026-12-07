package sbx

import (
	"bytes"
	"strings"
	"testing"
)

func TestRestoreTerminalWritesTheResetSequenceToATerminal(t *testing.T) {
	var out bytes.Buffer
	restoreTerminal(&out, true)
	if out.String() != terminalReset {
		t.Errorf("wrote %q, want %q", out.String(), terminalReset)
	}
	for _, mode := range []string{"\x1b[?1000l", "\x1b[?1002l", "\x1b[?1003l", "\x1b[?1006l", "\x1b[?1015l", "\x1b[?1004l", "\x1b[?2004l", "\x1b[?25h"} {
		if !strings.Contains(terminalReset, mode) {
			t.Errorf("terminalReset lacks %q", mode)
		}
	}
}

func TestRestoreTerminalWritesNothingWithoutATerminal(t *testing.T) {
	var out bytes.Buffer
	restoreTerminal(&out, false)
	if out.Len() != 0 {
		t.Errorf("wrote %q to a non-terminal, want nothing", out.String())
	}
}

func TestTerminalResetLeavesTheAltScreenAndTheKittyKeyboardStackAlone(t *testing.T) {
	for _, risky := range []string{"\x1b[?1049l", "\x1b[<u"} {
		if strings.Contains(terminalReset, risky) {
			t.Errorf("terminalReset contains %q", risky)
		}
	}
}
