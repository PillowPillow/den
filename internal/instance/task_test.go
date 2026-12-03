package instance

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

func TestFinishTaskReportsARefusedRemoval(t *testing.T) {
	f := newFixture(t)
	rec := f.created(t, repos(repoEntry(f.committedRepo(t, "api"), false)))
	notes := writeFile(t, filepath.Join(rec.Repos[0].Mount, "notes.txt"), "work\n")
	f.fake.Responses["--no-input exec "+rec.Instance+" pgrep -x claude"] = sbx.Response{Err: exitStatus(1)}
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
