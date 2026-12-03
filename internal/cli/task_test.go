package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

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
