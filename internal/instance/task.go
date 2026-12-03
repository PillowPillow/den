package instance

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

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

// validSessionID accepts exactly what NewSessionID returns: 8-4-4-4-12 lowercase hex, version
// nibble 4, variant nibble 8, 9, a or b.
func validSessionID(id string) bool {
	if len(id) != 36 || id[14] != '4' || !strings.ContainsRune("89ab", rune(id[19])) {
		return false
	}
	for i, c := range []byte(id) {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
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
	// The id is the pattern of the `pkill -f` an interrupted run sends: "" or a short id would match
	// every process in the VM, on a Live instance someone else's attached Claude included. Only the
	// form NewSessionID draws passes, checked before ensure so that a refusal has no side effect.
	if !validSessionID(t.SessionID) {
		return fmt.Errorf("session id %q is not a lowercase UUID v4", t.SessionID)
	}
	o.NoInput = "den task"
	p, rec, err := ensure(ctx, d, o)
	if err != nil {
		return err
	}
	args := taskArgs(rec, p.Workdir, p.Resolved.AddDirs, t)
	err = d.Sbx.Pipe(ctx, args...)
	code, exited := sbx.ExitCodeOf(err)
	// An sbx exec that ends with no exit status (a signal, a closed stdout under `| head`) leaves this
	// call's claude running in the VM as a Ctrl-C does, so it gets the same stop.
	finishTask(ctx, d, rec.Instance, t.SessionID, p.State == Absent, ctx.Err() != nil || (err != nil && !exited))
	// After a Ctrl-C or SIGTERM, sbx may exit on its own (130) before den's cancellation kills it: that
	// status answers the signal, not the prompt, so den reports the interruption and exits 1.
	if exited && code > 0 && ctx.Err() == nil {
		return &sbx.ChildExit{Code: code}
	}
	return hidePrompt(err, args)
}

// stopPoll and stopBound pace the wait for an interrupted claude to end: stopBound bounds the polling
// between probes, not a probe itself, which the 2-minute cleanup context cuts if it hangs. Variables
// so tests shorten them.
var stopPoll, stopBound = 200 * time.Millisecond, 5 * time.Second

// finishTask removes the instance when this call created it, whatever claude's status: an instance
// den task found (Live, or Recorded and recreated) belongs to whoever made it, and stays. Before the
// removal it asks the VM for any other claude (`pgrep -c -x claude` matches the one of a `den up`
// attach and of an `sbx exec` alike): a second session, attached while this one ran, must not lose
// its VM. Only status 1 together with a stdout of exactly "0" removes: procps prints the count 0
// and exits 1 when nothing matches, whereas status 1 alone could be sbx's own failure, which puts
// its messages on stderr, not a count on stdout (Run returns stdout even with an error). A match or any other outcome (pgrep missing, the
// VM gone, sbx failing, no exit status) keeps the instance, since a VM wrongly kept costs a `den rm`
// and one wrongly removed costs someone's session. The check and the removal still race a claude
// started between them. Remove never forces, so a dirty worktree keeps everything and its refusal,
// which names the files and the remedy, becomes a warning: claude's status stays the exit status.
//
// interrupted is a Ctrl-C, a SIGTERM or an `sbx exec` that ended with no exit status. After a signal
// to den, ctx is already canceled, so every step runs on a copy that ignores the cancellation; it
// carries a bound of its own because root's NotifyContext swallows a second Ctrl-C until den
// returns, and a cleanup stuck on sbx would leave no way out. Killing the
// local `sbx exec` does not reliably reach the claude it started in the VM, so den kills it there,
// by its session id, which names this call's claude and no other (Live instance included: that claude
// is still this call's). Its status is not read: 1 only means claude ended first. The `pgrep -c -x claude`
// check would then find the dying claude and keep the instance, so a created instance waits until
// `pgrep -c -f <session>` answers 1 with the count 0; a bound reached or any other answer keeps it,
// with its own warning.
func finishTask(ctx context.Context, d Deps, instance, sessionID string, created, interrupted bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	if interrupted {
		_, _ = d.Sbx.Run(ctx, "--no-input", "exec", instance, "pkill", "-f", sessionID)
		if created {
			switch ended, err := sessionEnded(ctx, d, instance, sessionID); {
			case err != nil:
				fmt.Fprintf(d.Err, "warning: kept %s: cannot tell whether its Claude stopped (%v) — run `den rm %s`\n", instance, err, instance)
				return
			case !ended:
				fmt.Fprintf(d.Err, "warning: kept %s: its Claude did not stop — run `den rm %s`\n", instance, instance)
				return
			}
		}
	}
	if !created {
		return
	}
	out, err := d.Sbx.Run(ctx, "--no-input", "exec", instance, "pgrep", "-c", "-x", "claude")
	switch code, ok := sbx.ExitCodeOf(err); {
	case err == nil:
		fmt.Fprintf(d.Err, "warning: kept %s: another Claude runs in it — run `den rm %s` when it ends\n", instance, instance)
		return
	case !ok || code != 1 || strings.TrimSpace(string(out)) != "0":
		fmt.Fprintf(d.Err, "warning: kept %s: cannot tell whether another Claude runs in it (%v) — run `den rm %s`\n", instance, err, instance)
		return
	}
	if err := Remove(ctx, d, instance, false); err != nil {
		fmt.Fprintf(d.Err, "warning: kept %s: %v\n", instance, err)
	}
}

// sessionEnded polls `pgrep -c -f <session>` every stopPoll until it answers 1 with the count 0, "no
// such process", for at most stopBound; a match past the bound or ctx running out reports false. Any
// other answer (the VM gone, sbx failing, status 1 without the count, as in finishTask's check) is
// returned as the error: that probe saw nothing either way.
func sessionEnded(ctx context.Context, d Deps, instance, sessionID string) (bool, error) {
	deadline := time.Now().Add(stopBound)
	for {
		out, err := d.Sbx.Run(ctx, "--no-input", "exec", instance, "pgrep", "-c", "-f", sessionID)
		if err != nil {
			if code, ok := sbx.ExitCodeOf(err); ok && code == 1 && strings.TrimSpace(string(out)) == "0" {
				return true, nil
			}
			return false, err
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-time.After(stopPoll):
		}
	}
}
