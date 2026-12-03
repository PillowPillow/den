package instance

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PillowPillow/den/v2/internal/registry"
	"github.com/PillowPillow/den/v2/internal/sbx"
)

type exitStatus int

func (e exitStatus) Error() string { return "exit" }
func (e exitStatus) ExitCode() int { return int(e) }

func taskRecord() registry.Record {
	return registry.Record{
		Instance: "am", Start: "/h/a",
		Repos: []registry.Repo{{Name: "a", Target: "/h/a"}, {Name: "b", Target: "/h/b"}},
	}
}

func TestTaskArgsRunsClaudePrintWithTheSessionAndThePromptLast(t *testing.T) {
	got := taskArgs(taskRecord(), "", true, TaskOptions{Prompt: "- fix it", JSON: true, SessionID: "id-1"})
	want := []string{"--no-input", "exec", "-w", "/h/a", "-e", "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1", "am",
		"claude", "--dangerously-skip-permissions", "-p", "--session-id", "id-1", "--output-format", "json",
		"--add-dir", "/h/b", "--", "- fix it"}
	if !slices.Equal(got, want) {
		t.Errorf("args %q, want %q", got, want)
	}
}

func TestTaskArgsWithoutAddDirsHasNoVariable(t *testing.T) {
	got := taskArgs(taskRecord(), "", false, TaskOptions{Prompt: "fix it", SessionID: "id-1"})
	want := []string{"--no-input", "exec", "-w", "/h/a", "am",
		"claude", "--dangerously-skip-permissions", "-p", "--session-id", "id-1", "--", "fix it"}
	if !slices.Equal(got, want) {
		t.Errorf("args %q, want %q", got, want)
	}
}

func TestNewSessionIDIsAVersion4UUID(t *testing.T) {
	a, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 36 || a[14] != '4' || !slices.Contains([]byte("89ab"), a[19]) || a == b {
		t.Errorf("ids %q %q", a, b)
	}
}

func TestTaskRefusesASessionIDThatIsNotAVersion4UUIDBeforeAnySbxCall(t *testing.T) {
	for _, id := range []string{"", "1", "00000000-0000-4000-8000-00000000000", "00000000-0000-1000-8000-000000000001",
		"00000000-0000-4000-c000-000000000001", "0000000A-0000-4000-8000-000000000001", "00000000x0000-4000-8000-000000000001"} {
		f := newFixture(t)
		f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
		err := Task(context.Background(), f.deps(), Options{Nest: "am", Branch: "feat"}, TaskOptions{Prompt: "fix it", SessionID: id})
		if err == nil || !strings.Contains(err.Error(), "session id") {
			t.Errorf("session id %q: err %v, want a session id refusal", id, err)
		}
		if len(f.fake.Calls) > 0 || len(f.fake.Pipes) > 0 {
			t.Errorf("session id %q: sbx called: %v %v", id, f.fake.Calls, f.fake.Pipes)
		}
	}
}

func TestValidSessionIDAcceptsWhatNewSessionIDDraws(t *testing.T) {
	for range 100 {
		id, err := NewSessionID()
		if err != nil {
			t.Fatal(err)
		}
		if !validSessionID(id) {
			t.Fatalf("refused %q", id)
		}
	}
}

func TestFinishTaskReportsARefusedRemoval(t *testing.T) {
	f := newFixture(t)
	rec := f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
	notes := writeFile(t, filepath.Join(rec.Repos[0].Mount, "notes.txt"), "work\n")
	f.fake.Responses["--no-input exec "+rec.Instance+" pgrep -c -x claude"] = sbx.Response{Output: []byte("0\n"), Err: exitStatus(1)}
	var stderr bytes.Buffer
	d := f.deps()
	d.Err = &stderr

	finishTask(context.Background(), d, rec.Instance, "id-1", true, false)

	if f.removedVM() {
		t.Errorf("the VM went despite the refusal: %v", f.fake.Calls)
	}
	mustExist(t, recordPath(t, f.home, rec.Instance), notes)
	if got := stderr.String(); !strings.Contains(got, "warning: kept "+rec.Instance) || !strings.Contains(got, "notes.txt") {
		t.Errorf("stderr %q, want the kept instance and notes.txt named", got)
	}
}

func TestFinishTaskKeepsACreatedInstanceWhenTheCheckIsUnclear(t *testing.T) {
	for name, r := range map[string]sbx.Response{
		"status 1, no count": {Err: exitStatus(1)},
		"status 1, a count":  {Output: []byte("2\n"), Err: exitStatus(1)},
		"no exit status":     {Output: []byte("0\n"), Err: errors.New("sbx: not signed in")},
		"another status":     {Output: []byte("0\n"), Err: exitStatus(125)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
			f.fake.Responses["--no-input exec "+rec.Instance+" pgrep -c -x claude"] = r
			var stderr bytes.Buffer
			d := f.deps()
			d.Err = &stderr

			finishTask(context.Background(), d, rec.Instance, "id-1", true, false)

			if f.removedVM() {
				t.Errorf("the VM went: %v", f.fake.Calls)
			}
			mustExist(t, recordPath(t, f.home, rec.Instance))
			if got := stderr.String(); !strings.Contains(got, "cannot tell whether another Claude runs in it") {
				t.Errorf("stderr %q, want cannot tell", got)
			}
		})
	}
}

func canceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func shortenStop(t *testing.T) {
	t.Helper()
	poll, bound := stopPoll, stopBound
	stopPoll, stopBound = time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { stopPoll, stopBound = poll, bound })
}

func TestFinishTaskStopsThisSessionWhenInterrupted(t *testing.T) {
	shortenStop(t)
	fake := &sbx.Fake{}
	d := Deps{Sbx: fake, Out: io.Discard, Err: io.Discard}

	finishTask(canceled(), d, "am", "id-1", false, true)

	if !fake.HasCalled("--no-input", "exec", "am", "pkill", "-f", "id-1") {
		t.Errorf("no pkill of this session: %v", fake.Calls)
	}
	if fake.HasCalled("--no-input", "exec", "am", "pgrep", "-c", "-x", "claude") {
		t.Errorf("checked for another Claude in an instance it did not create: %v", fake.Calls)
	}
}

func TestFinishTaskWaitsForThisSessionToEndBeforeTheCheck(t *testing.T) {
	shortenStop(t)
	f := newFixture(t)
	rec := f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
	pkill := "--no-input exec " + rec.Instance + " pkill -f id-1"
	pgrep := "--no-input exec " + rec.Instance + " pgrep -c -f id-1"
	check := "--no-input exec " + rec.Instance + " pgrep -c -x claude"
	f.fake.Queued = map[string][]sbx.Response{pgrep: {{Output: []byte("1\n")}, {Output: []byte("0\n"), Err: exitStatus(1)}}}
	f.fake.Responses[check] = sbx.Response{Output: []byte("0\n"), Err: exitStatus(1)}

	finishTask(canceled(), f.deps(), rec.Instance, "id-1", true, true)

	var order []string
	for _, c := range f.fake.Calls {
		if k := strings.Join(c, " "); k == pkill || k == pgrep || k == check {
			order = append(order, k)
		}
	}
	if want := []string{pkill, pgrep, pgrep, check}; !slices.Equal(order, want) {
		t.Errorf("order %q, want %q", order, want)
	}
	if !f.removedVM() {
		t.Errorf("the VM stayed: %v", f.fake.Calls)
	}
	mustBeGone(t, recordPath(t, f.home, rec.Instance))
}

func TestFinishTaskKeepsTheInstanceWhenItsClaudeDoesNotStop(t *testing.T) {
	shortenStop(t)
	f := newFixture(t)
	rec := f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
	f.fake.Responses["--no-input exec "+rec.Instance+" pgrep -c -f id-1"] = sbx.Response{}
	var stderr bytes.Buffer
	d := f.deps()
	d.Err = &stderr

	finishTask(canceled(), d, rec.Instance, "id-1", true, true)

	if f.fake.HasCalled("--no-input", "exec", rec.Instance, "pgrep", "-c", "-x", "claude") {
		t.Errorf("checked for another Claude although this one did not stop: %v", f.fake.Calls)
	}
	if f.removedVM() {
		t.Errorf("the VM went: %v", f.fake.Calls)
	}
	mustExist(t, recordPath(t, f.home, rec.Instance))
	if got := stderr.String(); !strings.Contains(got, "did not stop") {
		t.Errorf("stderr %q, want did not stop", got)
	}
}

func TestFinishTaskKeepsTheInstanceWhenItCannotTellWhetherItsClaudeStopped(t *testing.T) {
	shortenStop(t)
	for name, r := range map[string]sbx.Response{
		"another status":     {Err: exitStatus(125)},
		"status 1, no count": {Err: exitStatus(1)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
			f.fake.Responses["--no-input exec "+rec.Instance+" pgrep -c -f id-1"] = r
			var stderr bytes.Buffer
			d := f.deps()
			d.Err = &stderr

			finishTask(canceled(), d, rec.Instance, "id-1", true, true)

			if f.fake.HasCalled("--no-input", "exec", rec.Instance, "pgrep", "-c", "-x", "claude") {
				t.Errorf("checked for another Claude although this one may still run: %v", f.fake.Calls)
			}
			if f.removedVM() {
				t.Errorf("the VM went: %v", f.fake.Calls)
			}
			mustExist(t, recordPath(t, f.home, rec.Instance))
			got := stderr.String()
			if !strings.Contains(got, "cannot tell whether its Claude stopped") || strings.Contains(got, "did not stop") {
				t.Errorf("stderr %q, want cannot tell whether its Claude stopped", got)
			}
		})
	}
}

func TestTaskReportsTheInterruptionWhenSbxExitsOnItsOwnAfterCtrlC(t *testing.T) {
	shortenStop(t)
	f := newFixture(t)
	f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
	f.fake.PipeErr = &sbx.ExecError{Bin: "sbx", Args: []string{"exec", "fix it"}, Err: exitStatus(130), Cancellation: context.Canceled}

	err := Task(canceled(), f.deps(), Options{Nest: "am", Branch: "feat"},
		TaskOptions{Prompt: "fix it", SessionID: "00000000-0000-4000-8000-000000000001"})

	var child *sbx.ChildExit
	if errors.As(err, &child) || !errors.Is(err, context.Canceled) {
		t.Errorf("err %v, want the interruption, not claude's status", err)
	}
	if err != nil && strings.Contains(err.Error(), "fix it") {
		t.Errorf("err %q shows the prompt", err)
	}
}

func TestFinishTaskSendsNoKillWhenNotInterrupted(t *testing.T) {
	fake := &sbx.Fake{Default: sbx.Response{Err: exitStatus(1)}}
	d := Deps{Sbx: fake, Out: io.Discard, Err: io.Discard}

	finishTask(context.Background(), d, "am", "id-1", true, false)

	if fake.HasCalled("--no-input", "exec", "am", "pkill") || fake.HasCalled("--no-input", "exec", "am", "pgrep", "-f") {
		t.Errorf("killed or polled a session that was not interrupted: %v", fake.Calls)
	}
}
