package sbx

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
)

type recordingTerminal struct{ calls []string }

func (r *recordingTerminal) save() func() {
	r.calls = append(r.calls, "save")
	return func() { r.calls = append(r.calls, "restore") }
}

func (r *recordingTerminal) reset(childFailed bool) {
	if childFailed {
		r.calls = append(r.calls, "reset(failed)")
		return
	}
	r.calls = append(r.calls, "reset")
}

func (r *recordingTerminal) discardInput() { r.calls = append(r.calls, "discard") }

func TestAttachResetsThenRestoresTheTerminalAfterACleanExit(t *testing.T) {
	tty := &recordingTerminal{}
	e := &Exec{Bin: "sh", tty: tty}
	if err := e.Attach(context.Background(), "-c", "exit 0"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"save", "reset", "restore"}; !slices.Equal(tty.calls, want) {
		t.Errorf("calls = %v, want %v", tty.calls, want)
	}
}

func TestAttachDiscardsPendingInputWhenSbxDies(t *testing.T) {
	tty := &recordingTerminal{}
	e := &Exec{Bin: "sh", tty: tty}
	if err := e.Attach(context.Background(), "-c", "kill -9 $$"); err == nil {
		t.Fatal("expected an error from a killed process")
	}
	if want := []string{"save", "reset(failed)", "discard", "restore"}; !slices.Equal(tty.calls, want) {
		t.Errorf("calls = %v, want %v", tty.calls, want)
	}
}

func TestRestoreTerminalWritesTheResetSequenceToATerminal(t *testing.T) {
	var out bytes.Buffer
	restoreTerminal(&out, true, false)
	if out.String() != terminalReset {
		t.Errorf("wrote %q, want %q", out.String(), terminalReset)
	}
	for _, mode := range []string{"\x1b[?1000l", "\x1b[?1002l", "\x1b[?1003l", "\x1b[?1005l", "\x1b[?1006l", "\x1b[?1015l", "\x1b[?1004l", "\x1b[?2004l", "\x1b[?25h"} {
		if !strings.Contains(terminalReset, mode) {
			t.Errorf("terminalReset lacks %q", mode)
		}
	}
}

func TestRestoreTerminalResetsTheKeyboardModesOnlyAfterAFailure(t *testing.T) {
	var clean, failed bytes.Buffer
	restoreTerminal(&clean, true, false)
	restoreTerminal(&failed, true, true)
	for _, mode := range []string{"\x1b[=0u", "\x1b[>4m"} {
		if strings.Contains(clean.String(), mode) {
			t.Errorf("clean exit wrote %q", mode)
		}
		if !strings.Contains(failed.String(), mode) {
			t.Errorf("failed attach lacks %q", mode)
		}
	}
	if !strings.HasPrefix(failed.String(), terminalReset) {
		t.Errorf("failed attach wrote %q, want terminalReset first", failed.String())
	}
}

func TestRestoreTerminalWritesNothingWithoutATerminal(t *testing.T) {
	var out bytes.Buffer
	restoreTerminal(&out, false, true)
	if out.Len() != 0 {
		t.Errorf("wrote %q to a non-terminal, want nothing", out.String())
	}
}

func TestTerminalResetLeavesTheAltScreenAndTheKittyKeyboardStackAlone(t *testing.T) {
	for _, risky := range []string{"\x1b[?1049l", "\x1b[<u"} {
		if strings.Contains(resetSequence(true), risky) {
			t.Errorf("reset sequence contains %q", risky)
		}
	}
}
