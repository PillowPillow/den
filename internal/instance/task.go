package instance

import (
	"context"
	"crypto/rand"
	"fmt"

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
	env, dirs := addDirArgs(r, start, addDirs)
	args := append(append([]string{"--no-input", "exec", "-w", start}, env...), r.Instance,
		"claude", "--dangerously-skip-permissions", "-p", "--session-id", t.SessionID)
	if t.JSON {
		args = append(args, "--output-format", "json")
	}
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
	finishTask(ctx, d, rec.Instance, t.SessionID, p.State == Absent, false)
	if code, ok := sbx.ExitCodeOf(err); ok && code > 0 {
		return &sbx.ChildExit{Code: code}
	}
	return hidePrompt(err, args)
}

// finishTask removes the instance when this call created it, whatever claude's status: an instance
// den task found (Live, or Recorded and recreated) belongs to whoever made it, and stays. Before the
// removal it asks the VM for any other claude (`pgrep -x claude` matches the one of a `den up`
// attach and of an `sbx exec` alike): a second session, attached while this one ran, must not lose
// its VM. Only pgrep's status 1, "no such process", removes; a match or any other outcome (pgrep
// missing, the VM gone, sbx failing) keeps the instance, since a VM wrongly kept costs a `den rm`
// and one wrongly removed costs someone's session. The check and the removal still race a claude
// started between them. Remove never forces, so a dirty worktree keeps everything and its refusal,
// which names the files and the remedy, becomes a warning: claude's status stays the exit status.
func finishTask(ctx context.Context, d Deps, instance, sessionID string, created, interrupted bool) {
	if !created {
		return
	}
	_, err := d.Sbx.Run(ctx, "--no-input", "exec", instance, "pgrep", "-x", "claude")
	switch code, ok := sbx.ExitCodeOf(err); {
	case err == nil:
		fmt.Fprintf(d.Err, "warning: kept %s: another Claude runs in it — run `den rm %s` when it ends\n", instance, instance)
		return
	case !ok || code != 1:
		fmt.Fprintf(d.Err, "warning: kept %s: cannot tell whether another Claude runs in it (%v) — run `den rm %s`\n", instance, err, instance)
		return
	}
	if err := Remove(ctx, d, instance, false); err != nil {
		fmt.Fprintf(d.Err, "warning: kept %s: %v\n", instance, err)
	}
}
