package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PillowPillow/den/v2/internal/registry"
	"github.com/PillowPillow/den/v2/internal/sbx"
)

const testSessionID = "00000000-0000-4000-8000-000000000001"

func (f *upFixture) task(args ...string) error { return f.up2("task", args...) }

func liveAmTaskArgs(prompt string, json bool) []string {
	args := []string{"--no-input", "exec", "-w", "/h/dev/am-backend", "am",
		"claude", "--dangerously-skip-permissions", "-p", "--session-id", testSessionID}
	if json {
		args = append(args, "--output-format", "json")
	}
	return append(args, "--", prompt)
}

func TestTaskOnALiveInstancePipesClaudeAndKeepsIt(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	if err := f.task("am", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	want := liveAmTaskArgs("fix the tests", false)
	if len(f.fake.Pipes) != 1 || !slices.Equal(f.fake.Pipes[0], want) {
		t.Errorf("pipes %q, want one %q", f.fake.Pipes, want)
	}
	if f.hasEnvCreate() {
		t.Errorf("created a live instance: %v", f.fake.Calls)
	}
	for _, c := range f.fake.Calls {
		if line := strings.Join(c, " "); strings.Contains(line, "env rm") || slices.Contains(c, "rm") {
			t.Errorf("removed the instance: %v", c)
		}
	}
	if f.out.Len() != 0 {
		t.Errorf("den wrote to stdout: %q", f.out.String())
	}
}

func TestTaskRefusesABadPromptBeforeAnySbxCall(t *testing.T) {
	for _, args := range [][]string{
		{"am"}, {"am", "text"}, {"am", "--"}, {"am", "--", ""}, {"am", "--", "  "},
		{"am", "--", "a", "b"}, {"am", "--", "update"},
	} {
		f := newUpFixture(t)
		f.liveAm(t, "stale")
		err := f.task(args...)
		if err == nil {
			t.Errorf("%q: want a refusal", args)
			continue
		}
		if len(f.fake.Calls) != 0 {
			t.Errorf("%q: sbx calls %v, want none", args, f.fake.Calls)
		}
		if len(args) == 4 && args[2] == "a" && !strings.HasPrefix(err.Error(), "den task takes") {
			t.Errorf("%q: error %q, want it to start with `den task takes`", args, err)
		}
	}
}

func TestTaskRefusesInteractive(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	want := "-i cannot be used with den task: it never asks — use --only/--without to pick the optional repos"
	if err := f.task("am", "-i", "--", "fix the tests"); err == nil || err.Error() != want {
		t.Fatalf("err %v, want %q", err, want)
	}
	if len(f.fake.Calls) != 0 {
		t.Errorf("sbx calls %v, want none", f.fake.Calls)
	}
}

func TestTaskRefusalsNameTheirRemedy(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	want := "den task needs `--` and a prompt — run `den task <nest> [options] -- \"<prompt>\"`"
	if err := f.task("am"); err == nil || err.Error() != want {
		t.Errorf("no `--`: %v, want %q", err, want)
	}
	want = "the prompt after `--` is empty — den task needs one: `den task <nest> [options] -- \"<prompt>\"`"
	if err := f.task("am", "--", " "); err == nil || err.Error() != want {
		t.Errorf("blank prompt: %v, want %q", err, want)
	}
}

func TestTaskPropagatesClaudesExitCode(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	f.fake.PipeErr = exitErr(2)
	err := f.task("am", "--", "fix the tests")
	if code, den := ExitStatus(err); code != 2 || den {
		t.Errorf("ExitStatus = (%d, %v), want (2, false); err %v", code, den, err)
	}
}

func TestTaskHidesThePromptInAnSbxError(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	f.fake.PipeErr = &sbx.ExecError{Bin: "sbx", Args: liveAmTaskArgs("fix the tests", false), Err: errors.New("boom")}
	err := f.task("am", "--", "fix the tests")
	if err == nil || !strings.Contains(err.Error(), "<prompt>") || strings.Contains(err.Error(), "fix the tests") {
		t.Errorf("err %v, want <prompt> in place of the prompt", err)
	}
}

func TestTaskWithJSONAsksClaudeForJSON(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	if err := f.task("am", "--json", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	if want := liveAmTaskArgs("fix the tests", true); !f.fake.HasPiped(want...) {
		t.Errorf("pipes %q, want %q", f.fake.Pipes, want)
	}
}

const pgrepKey = "--no-input exec am pgrep -c -x claude"

func (f *upFixture) amOnARealDir(t *testing.T, pgrep sbx.Response) {
	t.Helper()
	api := f.dir(t, "api")
	f.project(t, [2]string{"am", "repos: [{path: " + api + "}]"})
	f.fake.Responses[pgrepKey] = pgrep
}

func (f *upFixture) callIndex(line string) int {
	for i, c := range f.fake.Calls {
		if strings.Join(c, " ") == line {
			return i
		}
	}
	return -1
}

func (f *upFixture) pipeIndex() int {
	for i, c := range f.fake.Calls {
		if slices.Contains(c, "claude") && slices.Contains(c, "-p") {
			return i
		}
	}
	return -1
}

func (f *upFixture) recordGone(t *testing.T) {
	t.Helper()
	if _, err := registry.Read(f.home, "am"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("record of am: %v, want it gone", err)
	}
	if _, err := os.Stat(filepath.Join(f.proj, ".den", "run", "am")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("run dir of am: %v, want it gone", err)
	}
}

func (f *upFixture) recordKept(t *testing.T) {
	t.Helper()
	if _, err := registry.Read(f.home, "am"); err != nil {
		t.Errorf("record of am: %v, want it kept", err)
	}
}

func TestTaskRemovesTheInstanceItCreated(t *testing.T) {
	f := newUpFixture(t)
	f.amOnARealDir(t, sbx.Response{Output: []byte("0\n"), Err: exitErr(1)})
	if err := f.task("am", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	if !f.hasEnvCreate() {
		t.Fatalf("no env create: %v", f.fake.Calls)
	}
	f.recordGone(t)
	if pipe, pgrep := f.pipeIndex(), f.callIndex(pgrepKey); pipe < 0 || pgrep < pipe {
		t.Errorf("order: pipe %d, pgrep %d in %v", pipe, pgrep, f.fake.Calls)
	}
}

func TestTaskRemovesTheInstanceItCreatedWhenClaudeFails(t *testing.T) {
	f := newUpFixture(t)
	f.amOnARealDir(t, sbx.Response{Output: []byte("0\n"), Err: exitErr(1)})
	f.fake.PipeErr = exitErr(1)
	err := f.task("am", "--", "fix the tests")
	f.recordGone(t)
	if code, den := ExitStatus(err); code != 1 || den {
		t.Errorf("ExitStatus = (%d, %v), want (1, false); err %v", code, den, err)
	}
}

func TestTaskStopsItsClaudeThenRemovesWhenSbxExecEndsWithNoStatus(t *testing.T) {
	f := newUpFixture(t)
	f.amOnARealDir(t, sbx.Response{Output: []byte("0\n"), Err: exitErr(1)})
	pkill := "--no-input exec am pkill -f " + testSessionID
	f.fake.Responses["--no-input exec am pgrep -c -f "+testSessionID] = sbx.Response{Output: []byte("0\n"), Err: exitErr(1)}
	f.fake.PipeErr = &sbx.ExecError{Bin: "sbx", Args: []string{"exec", "fix the tests"}, Err: errors.New("signal: broken pipe")}
	err := f.task("am", "--", "fix the tests")
	if pipe, kill := f.pipeIndex(), f.callIndex(pkill); pipe < 0 || kill < pipe {
		t.Errorf("order: pipe %d, pkill %d in %v", pipe, kill, f.fake.Calls)
	}
	f.recordGone(t)
	if code, den := ExitStatus(err); code != 1 || !den || strings.Contains(err.Error(), "fix the tests") {
		t.Errorf("ExitStatus = (%d, %v), want (1, true) with the prompt hidden; err %v", code, den, err)
	}
}

func TestTaskKeepsACreatedInstanceWhereAnotherClaudeRuns(t *testing.T) {
	f := newUpFixture(t)
	f.amOnARealDir(t, sbx.Response{})
	if err := f.task("am", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	f.recordKept(t)
	if !strings.Contains(f.err.String(), "another Claude runs in it") {
		t.Errorf("stderr %q, want the other Claude named", f.err.String())
	}
}

func TestTaskKeepsACreatedInstanceWhenTheCheckFails(t *testing.T) {
	f := newUpFixture(t)
	f.amOnARealDir(t, sbx.Response{Err: exitErr(127)})
	if err := f.task("am", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	f.recordKept(t)
	if !strings.Contains(f.err.String(), "cannot tell whether") {
		t.Errorf("stderr %q, want the failed check named", f.err.String())
	}
}

func TestTaskKeepsARecordedInstanceItRecreated(t *testing.T) {
	f := newUpFixture(t)
	rec := f.mountedAm(t)
	f.project(t, [2]string{"am", "repos: [{path: " + rec.Repos[0].Repo + "}]"})
	f.fake.Responses[pgrepKey] = sbx.Response{Output: []byte("0\n"), Err: exitErr(1)}
	if err := f.task("am", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	if !f.hasEnvCreate() {
		t.Fatalf("no env create: %v", f.fake.Calls)
	}
	if f.callIndex(pgrepKey) >= 0 {
		t.Errorf("checked for another Claude in a recorded instance: %v", f.fake.Calls)
	}
	f.recordKept(t)
}

func TestTaskKeepsALiveInstance(t *testing.T) {
	f := newUpFixture(t)
	f.liveAm(t, "stale")
	f.fake.Responses[pgrepKey] = sbx.Response{Output: []byte("0\n"), Err: exitErr(1)}
	if err := f.task("am", "--", "fix the tests"); err != nil {
		t.Fatal(err)
	}
	if f.callIndex(pgrepKey) >= 0 {
		t.Errorf("checked for another Claude in a live instance: %v", f.fake.Calls)
	}
	f.recordKept(t)
}
