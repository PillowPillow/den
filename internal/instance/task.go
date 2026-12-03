package instance

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/PillowPillow/den/v2/internal/registry"
	"github.com/PillowPillow/den/v2/internal/sbx"
)

// TaskOptions is what den task adds to Options: the prompt, never recorded nor hashed (P18), and the
// session id den draws per call, which names the transcript and singles out this claude in the VM.
type TaskOptions struct {
	Prompt    string
	JSON      bool
	SessionID string
}

// NewSessionID returns a random UUID v4, the form claude's --session-id requires.
func NewSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("drawing a session id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// taskArgs is the sbx argv of one `claude -p`, built on Attach's rules: the add_dirs variable rides
// on this exec (sbx exec -e), and the prompt follows a `--` of its own, so a prompt that starts with
// `-` is not read as a flag and --add-dir does not swallow it as one more folder (P17, P18). No --settings:
// the kit's settings apply as they do to den up.
func taskArgs(r registry.Record, workdir string, addDirs bool, t TaskOptions) []string {
	start := startOf(r, workdir)
	args := []string{"--no-input", "exec", "-w", start}
	claude := []string{"claude", "--dangerously-skip-permissions", "-p", "--session-id", t.SessionID}
	if t.JSON {
		claude = append(claude, "--output-format", "json")
	}
	var dirs []string
	if addDirs {
		for _, repo := range r.Repos {
			if _, held := relUnder(start, repo.Target); !held {
				dirs = append(dirs, "--add-dir", repo.Target)
			}
		}
	}
	if len(dirs) > 0 {
		args = append(args, "-e", "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1")
	}
	args = append(append(args, r.Instance), claude...)
	return append(append(args, dirs...), "--", t.Prompt)
}

// Task is Exec with claude -p as the command: it never asks, creates the instance unless its VM
// runs, and returns claude's own status as a *sbx.ChildExit.
func Task(ctx context.Context, d Deps, o Options, t TaskOptions) error {
	o.NoInput = true
	p, rec, err := ensure(ctx, d, o)
	if err != nil {
		return err
	}
	args := taskArgs(rec, p.Workdir, p.Resolved.AddDirs, t)
	err = d.Sbx.Pipe(ctx, args...)
	if code, ok := sbx.ExitCodeOf(err); ok && code > 0 {
		return &sbx.ChildExit{Code: code}
	}
	// ExecError renders its argv: a prompt of several lines would bury the cause den prints last.
	var failed *sbx.ExecError
	if errors.As(err, &failed) {
		shown := *failed
		shown.Args = append(slices.Clone(args[:len(args)-1]), "<prompt>")
		return &shown
	}
	return err
}
