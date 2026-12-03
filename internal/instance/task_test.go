package instance

import (
	"slices"
	"testing"

	"github.com/PillowPillow/den/v2/internal/registry"
)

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
