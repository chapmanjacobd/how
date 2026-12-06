package compose

import (
	"context"
	"testing"

	"github.com/chapmanjacobd/how/internal/docs"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/xdg"
)

func testDoc(options ...docs.Option) *docs.Docs {
	return &docs.Docs{Name: "test", Options: options}
}

func testCommandDoc(options ...docs.Option) index.CommandDocs {
	return commandDocs(testDoc(options...))
}

func TestApplyOptionsAddsCueFlag(t *testing.T) {
	doc := testCommandDoc(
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
	doc := testCommandDoc(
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
	doc := testCommandDoc(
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
	doc := testCommandDoc(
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
	doc := commandDocs(&docs.Docs{
		Name:           "git",
		FromCompletion: true,
		Options:        []docs.Option{{Long: "--graph", Description: "show the commit graph"}},
	})
	got, ok := applyOptions("git log --oneline", 7, optionTargets("git log with graph"), doc)
	if !ok || got != "git log --graph --oneline" {
		t.Errorf("applyOptions() = %q, %v; want git log --graph --oneline", got, ok)
	}
}

func TestCommandDocsReplacesDescriptionsWithCues(t *testing.T) {
	doc := commandDocs(testDoc(
		docs.Option{Long: "--recursive", Short: "-r", Description: "remove directories recursively"},
		docs.Option{Long: "--all", Short: "-a", Description: "do not ignore entries starting with ."},
		docs.Option{Long: "--show-hidden", Description: "include hidden entries"},
		docs.Option{Long: "--output", Description: "write output to a file", TakesValue: true},
	))
	byLong := make(map[string]index.Flag)
	for _, flag := range doc.Flags {
		byLong[flag.Long] = flag
	}
	if got := byLong["--recursive"].Cues; len(got) != 1 || got[0] != "recursive" {
		t.Errorf("--recursive cues = %v, want [recursive]", got)
	}
	if got := byLong["--all"].Cues; len(got) != 0 {
		t.Errorf("--all cues = %v, want none; the hidden cue matches its name, not its description", got)
	}
	if got := byLong["--show-hidden"].Cues; len(got) != 1 || got[0] != "hidden" {
		t.Errorf("--show-hidden cues = %v, want [hidden]", got)
	}
	if got := byLong["--output"].Cues; len(got) != 0 {
		t.Errorf("--output cues = %v, want none for a value option", got)
	}
}

func TestLookupDocsPrefersCatalogOverLocalDocs(t *testing.T) {
	catalog := index.DocsCatalog{
		"ls": {Name: "ls", Flags: []index.Flag{{Long: "--all", Short: "-a"}}},
	}
	called := false
	doc, ok := lookupDocsWith(context.Background(), xdg.Paths{}, catalog, "ls", "", func(context.Context, xdg.Paths, string, string) (*docs.Docs, error) {
		called = true
		return nil, docs.ErrNotFound
	})
	if !ok {
		t.Fatal("lookupDocsWith() did not use the catalog")
	}
	if called {
		t.Error("lookupDocsWith() consulted local documentation despite a catalog hit")
	}
	if len(doc.Flags) != 1 || doc.Flags[0].Long != "--all" {
		t.Errorf("lookupDocsWith() flags = %+v, want the catalog flag", doc.Flags)
	}
}

func TestLookupDocsFallsBackToLocalDocs(t *testing.T) {
	called := false
	doc, ok := lookupDocsWith(context.Background(), xdg.Paths{}, nil, "tool", "", func(context.Context, xdg.Paths, string, string) (*docs.Docs, error) {
		called = true
		return &docs.Docs{
			Name:    "tool",
			Options: []docs.Option{{Long: "--force", Description: "force the operation"}},
		}, nil
	})
	if !ok || !called {
		t.Fatalf("lookupDocsWith() = %+v, %v; want a local documentation fallback", doc, ok)
	}
	if len(doc.Flags) != 1 || doc.Flags[0].Long != "--force" {
		t.Errorf("lookupDocsWith() flags = %+v, want the local flag", doc.Flags)
	}
}

func TestBuildCatalogReportsProgress(t *testing.T) {
	var gotDone, gotTotal, captured int
	catalog := buildCatalog(context.Background(), xdg.Paths{}, []string{"go version"}, func(_ context.Context, _ xdg.Paths, base, sub string) (*docs.Docs, error) {
		return &docs.Docs{
			Name:    base,
			Options: []docs.Option{{Long: "--json", Description: "print JSON"}},
		}, nil
	}, func(done, total int) {
		gotDone, gotTotal = done, total
	}, func(n int) {
		captured = n
	})
	if len(catalog) != 1 {
		t.Fatalf("catalog = %+v, want one command", catalog)
	}
	if gotDone != 1 || gotTotal != 1 {
		t.Errorf("progress = %d/%d, want 1/1", gotDone, gotTotal)
	}
	if captured != 1 {
		t.Errorf("captured = %d, want 1", captured)
	}
}

func TestBuildCatalogUsesResolvedNameAndSkipsUnknownCommands(t *testing.T) {
	lookedUp := make(map[string]bool)
	catalog := buildCatalog(context.Background(), xdg.Paths{}, []string{
		"go log --oneline",
		"go log --graph",
		"go status",
		"not-a-real-command-xyz",
		"{{placeholder}}",
	}, func(_ context.Context, _ xdg.Paths, base, sub string) (*docs.Docs, error) {
		lookedUp[base+" "+sub] = true
		if base != "go" {
			return nil, docs.ErrNotFound
		}
		if sub == "log" {
			return &docs.Docs{
				Name: "go-log",
				Options: []docs.Option{
					{Long: "--graph", Description: "show the commit graph"},
				},
			}, nil
		}
		return &docs.Docs{
			Name:    "go",
			Options: []docs.Option{{Long: "--no-pager", Description: "do not pipe output into a pager"}},
		}, nil
	}, nil, nil)
	if !lookedUp["go log"] || !lookedUp["go status"] {
		t.Errorf("lookups = %v, want go log and go status", lookedUp)
	}
	if len(catalog) != 2 {
		t.Fatalf("catalog = %+v, want go and go-log", catalog)
	}
	if _, ok := catalog["go-log"]; !ok {
		t.Error("catalog is missing the resolved go-log entry")
	}
	if _, ok := catalog["go"]; !ok {
		t.Error("catalog is missing the go fallback entry")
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
