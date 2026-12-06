package compose

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/docs"
)

func testDoc(options ...docs.Option) *docs.Docs {
	return &docs.Docs{Name: "test", Options: options}
}

func TestApplyOptionsAddsCueFlag(t *testing.T) {
	doc := testDoc(
		docs.Option{Long: "--recursive", Short: "-r", Description: "remove directories and their contents recursively"},
		docs.Option{Long: "--force", Short: "-f", Description: "ignore nonexistent files and arguments, never prompt"},
	)
	got, ok := applyOptions("rm {{path}}", 2, optionTargets("remove files recursively"), doc)
	if !ok {
		t.Fatal("applyOptions() returned no change")
	}
	if got != "rm --recursive {{path}}" {
		t.Errorf("applyOptions() = %q", got)
	}
}

func TestApplyOptionsSkipsExistingAndValueOptions(t *testing.T) {
	doc := testDoc(
		docs.Option{Long: "--recursive", Short: "-r", Description: "remove directories recursively"},
		docs.Option{Long: "--filter", Description: "filter output by a condition", TakesValue: true},
	)
	if got, ok := applyOptions("rm -r {{path}}", 2, optionTargets("remove files recursively"), doc); ok {
		t.Errorf("applyOptions() = %q, want no change for an existing flag", got)
	}
	if got, ok := applyOptions("rm -rf {{path}}", 2, optionTargets("remove files recursively"), doc); ok {
		t.Errorf("applyOptions() = %q, want no change for a bundled flag", got)
	}
	if got, ok := applyOptions("tool", 4, optionTargets("tool with filter"), doc); ok {
		t.Errorf("applyOptions() = %q, want no change for an option that takes a value", got)
	}
}

func TestApplyOptionsUsesFlagNamesFromModifierClauses(t *testing.T) {
	doc := testDoc(
		docs.Option{Long: "--graph", Description: "show the commit history as a graph"},
		docs.Option{Long: "--reverse", Short: "-r", Description: "reverse the sort order"},
	)
	got, ok := applyOptions("git log --oneline", 7, optionTargets("git log with graph"), doc)
	if !ok || got != "git log --graph --oneline" {
		t.Errorf("applyOptions() = %q, %v; want git log --graph --oneline", got, ok)
	}

	got, ok = applyOptions("ls -l", 2, optionTargets("list with --reverse"), doc)
	if !ok || got != "ls --reverse -l" {
		t.Errorf("applyOptions() = %q, %v; want ls --reverse -l", got, ok)
	}
}

func TestApplyOptionsMatchesDescriptionCues(t *testing.T) {
	doc := testDoc(
		docs.Option{Long: "--all", Short: "-a", Description: "do not ignore entries starting with ."},
		docs.Option{Long: "--dry-run", Description: "perform a trial run with no changes made"},
	)
	got, ok := applyOptions("ls -l", 2, optionTargets("list hidden files"), doc)
	if !ok || got != "ls --all -l" {
		t.Errorf("applyOptions(hidden) = %q, %v; want ls --all -l", got, ok)
	}

	got, ok = applyOptions("rsync -av src/ dst/", 5, optionTargets("rsync dry run"), doc)
	if !ok || got != "rsync --dry-run -av src/ dst/" {
		t.Errorf("applyOptions(dry run) = %q, %v; want rsync --dry-run -av src/ dst/", got, ok)
	}
}

func TestDescriptionMatchesRejectsUnrelatedPrefix(t *testing.T) {
	if descriptionMatches("reorder predicates to speed up execution", "recursive") {
		t.Error("descriptionMatches() matched an unrelated word prefix")
	}
	if !descriptionMatches("remove directories recursively", "recursive") {
		t.Error("descriptionMatches() did not match recursively")
	}
}

func TestApplyOptionsInsertsCompletionFlagsAfterSubcommand(t *testing.T) {
	doc := &docs.Docs{
		Name:           "git",
		FromCompletion: true,
		Options:        []docs.Option{{Long: "--graph", Description: "show the commit graph"}},
	}
	got, ok := applyOptions("git log --oneline", 7, optionTargets("git log with graph"), doc)
	if !ok || got != "git log --graph --oneline" {
		t.Errorf("applyOptions() = %q, %v; want git log --graph --oneline", got, ok)
	}
}

func TestParseCommandPath(t *testing.T) {
	tests := []struct {
		command string
		base    string
		sub     string
		baseEnd int
		subEnd  int
	}{
		{"git log --oneline", "git", "log", 3, 7},
		{"docker ps -q | xargs -r docker inspect", "docker", "ps", 6, 9},
		{"find . -type f", "find", ".", 4, 6},
		{"rm -r {{path}}", "rm", "", 2, 0},
	}
	for _, tt := range tests {
		got := parseCommandPath(tt.command)
		if got.base != tt.base || got.sub != tt.sub || got.baseEnd != tt.baseEnd || got.subEnd != tt.subEnd {
			t.Errorf("parseCommandPath(%q) = %+v, want base=%q sub=%q baseEnd=%d subEnd=%d",
				tt.command, got, tt.base, tt.sub, tt.baseEnd, tt.subEnd)
		}
	}
}

func TestOptionTargetsHasNoFalsePositiveForPlainList(t *testing.T) {
	if targets := optionTargets("list files"); len(targets) != 0 {
		t.Errorf("optionTargets(list files) = %+v, want none", targets)
	}
}
