package compose

import (
	"context"
	"reflect"
	"sync"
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

func TestOptionsAddsDocumentedValueFlag(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{
			Long:        "--sort",
			Description: "sort by WORD instead of name: none, size, time",
			TakesValue:  true,
			ValueName:   "WORD",
			Values:      []string{"none", "size", "time"},
		},
	)
	catalog := index.DocsCatalog{"ls": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files sort by size", "ls -l")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "ls --sort=size -l" {
		t.Errorf("Options() = %q, want ls --sort=size -l", got)
	}
}

func TestOptionsAddsQuerySuppliedValueFlag(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{
			Long:        "--since",
			Description: "show commits more recent than <date>",
			TakesValue:  true,
			ValueName:   "date",
		},
	)
	doc.Name = "git-log"
	catalog := index.DocsCatalog{"git-log": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "git log since yesterday", "git log --oneline")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "git log --since=yesterday --oneline" {
		t.Errorf("Options() = %q, want git log --since=yesterday --oneline", got)
	}
}

func TestOptionsAddsTypedPlaceholder(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{
			Long:        "--output",
			Description: "write output to FILE",
			TakesValue:  true,
			ValueName:   "FILE",
			ValueKind:   docs.ValueKindFile,
		},
	)
	catalog := index.DocsCatalog{"curl": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "download output to file", "curl -O {{url}}")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "curl --output {{path}} -O {{url}}" {
		t.Errorf("Options() = %q, want curl --output {{path}} -O {{url}}", got)
	}
}

func TestOptionsAddsOptionalValueFlagWithoutValue(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--color", ValueName: "WHEN", OptionalValue: true},
	)
	catalog := index.DocsCatalog{"ls": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "ls color output", "ls -l")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "ls --color -l" {
		t.Errorf("Options() = %q, want ls --color -l", got)
	}
}

func TestOptionsAddsPowerShellCmdletFlag(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "-Recurse", Description: "Gets items recursively in all child items"},
	)
	catalog := index.DocsCatalog{"Get-ChildItem": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files recursively", "Get-ChildItem -Path {{path}}")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "Get-ChildItem -Recurse -Path {{path}}" {
		t.Errorf("Options() = %q, want Get-ChildItem -Recurse -Path {{path}}", got)
	}
}

func TestOptionsAddsPowerShellValueParameter(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "-Filter", TakesValue: true, ValueName: "String"},
	)
	catalog := index.DocsCatalog{"Get-ChildItem": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "Get-ChildItem -Filter '*.txt'", "Get-ChildItem")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "Get-ChildItem -Filter '*.txt'" {
		t.Errorf("Options() = %q, want Get-ChildItem -Filter '*.txt'", got)
	}
}

func TestOptionsAddsCmdSlashFlag(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "/Y", Description: "Suppress prompting to confirm creation of a destination file"},
	)
	catalog := index.DocsCatalog{"copy": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "copy /Y", "copy source destination")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "copy /Y source destination" {
		t.Errorf("Options() = %q, want copy /Y source destination", got)
	}
}

func TestOptionsRendersAttachedCmdValue(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "/T", TakesValue: true, ValueName: "color", Attached: true},
	)
	catalog := index.DocsCatalog{"tool.exe": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "tool /T:blue", "tool.exe")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "tool.exe /T:blue" {
		t.Errorf("Options() = %q, want tool.exe /T:blue", got)
	}
}

func TestOptionsRendersOptionalCmdValue(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "/A", OptionalValue: true, ValueName: "attributes", Attached: true},
	)
	catalog := index.DocsCatalog{"tool.exe": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "tool /A:archive", "tool.exe")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "tool.exe /A:archive" {
		t.Errorf("Options() = %q, want tool.exe /A:archive", got)
	}
}

func TestOptionsQuotesQuerySuppliedValue(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--since", TakesValue: true, ValueName: "date"},
	)
	doc.Name = "git-log"
	catalog := index.DocsCatalog{"git-log": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "git log since '2 weeks ago'", "git log --oneline")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "git log --since='2 weeks ago' --oneline" {
		t.Errorf("Options() = %q, want git log --since='2 weeks ago' --oneline", got)
	}
}

func TestOptionsSkipsFreeFormValueWithoutValue(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--format", TakesValue: true, ValueName: "FORMAT"},
	)
	catalog := index.DocsCatalog{"tool": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "tool format output", "tool"); ok {
		t.Errorf("Options() = %q, want no change without a grounded format value", got)
	}
}

func TestOptionsSkipsUndocumentedValueFlag(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{
			Long:        "--sort",
			Description: "sort by WORD instead of name: none, size, time",
			TakesValue:  true,
			ValueName:   "WORD",
			Values:      []string{"none", "size", "time"},
		},
	)
	catalog := index.DocsCatalog{"ls": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files sort by color", "ls -l"); ok {
		t.Errorf("Options() = %q, want no change for an undocumented value", got)
	}
}

func TestOptionsDoesNotDuplicateExistingValueFlag(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--since", TakesValue: true, ValueName: "date"},
	)
	catalog := index.DocsCatalog{"git-log": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "git log since yesterday", "git log --since=lastweek --oneline"); ok {
		t.Errorf("Options() = %q, want no change for an existing flag", got)
	}
}

func TestOptionTargetsCapturesExplicitValue(t *testing.T) {
	targets := optionTargets("list --sort=size")
	if len(targets) != 1 {
		t.Fatalf("optionTargets() = %+v, want one target", targets)
	}
	if got := targets[0].value; got != "size" {
		t.Errorf("target value = %q, want size", got)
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

func TestOptionsAddsKeywordFallback(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Short: "-S", Description: "sort by file size, largest first"},
	)
	catalog := index.DocsCatalog{"ls": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files largest first", "ls -l")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "ls -S -l" {
		t.Errorf("Options() = %q, want ls -S -l", got)
	}
}

func TestOptionsKeywordFallbackPrefersRareMatch(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--one", Description: "match large files"},
		docs.Option{Long: "--two", Description: "match files quickly"},
		docs.Option{Long: "--three", Description: "display other entries"},
	)
	catalog := index.DocsCatalog{"tool": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "tool match large", "tool")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "tool --one" {
		t.Errorf("Options() = %q, want tool --one", got)
	}
}

func TestOptionsSkipsAmbiguousKeywordFallback(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--first", Description: "sort largest first"},
		docs.Option{Long: "--largest", Description: "sort largest first"},
	)
	catalog := index.DocsCatalog{"ls": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list largest first", "ls -l"); ok {
		t.Errorf("Options() = %q, want no change for an ambiguous keyword match", got)
	}
}

func TestOptionsSkipsSingleKeywordMatch(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--size", Description: "print allocated size"},
	)
	catalog := index.DocsCatalog{"ls": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files by size", "ls -l"); ok {
		t.Errorf("Options() = %q, want no change for a single generic keyword", got)
	}
}

func TestOptionsAddsSingleDistinctiveKeyword(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Short: "-S", Description: "sort by file size, largest first"},
		docs.Option{Long: "--all", Description: "do not ignore entries starting with ."},
		docs.Option{Long: "--human-readable", Description: "print sizes in human readable format"},
		docs.Option{Long: "--directory", Description: "list directories themselves"},
	)
	catalog := index.DocsCatalog{"ls": doc}
	got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files largest", "ls -l")
	if !ok {
		t.Fatal("Options() returned no change")
	}
	if got != "ls -S -l" {
		t.Errorf("Options() = %q, want ls -S -l", got)
	}
}

func TestOptionsSkipsGenericSingleKeywordMatch(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--size", Description: "print allocated size"},
		docs.Option{Long: "--all", Description: "do not ignore entries starting with ."},
		docs.Option{Long: "--reverse", Description: "reverse order while sorting"},
	)
	catalog := index.DocsCatalog{"ls": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files size", "ls -l"); ok {
		t.Errorf("Options() = %q, want no change for a short generic keyword", got)
	}
}

func TestOptionsSkipsSingleKeywordInSmallOptionSet(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Short: "-S", Description: "sort by file size, largest first"},
	)
	catalog := index.DocsCatalog{"ls": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "list files largest", "ls -l"); ok {
		t.Errorf("Options() = %q, want no change when the option set is too small to establish rarity", got)
	}
}

func TestOptionsSkipsKeywordFallbackForNegatedQuery(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--delete", Description: "delete matching files"},
		docs.Option{Long: "--older", Description: "match older files"},
		docs.Option{Long: "--newer", Description: "match newer files"},
	)
	catalog := index.DocsCatalog{"find": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "find files without delete", "find . -type f"); ok {
		t.Errorf("Options() = %q, want no change for a negated query", got)
	}
}

func TestOptionsSkipsNegatedDescriptionKeywords(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--no-follow", Description: "do not follow symbolic links"},
	)
	catalog := index.DocsCatalog{"find": doc}
	if got, ok := Options(context.Background(), xdg.Paths{}, catalog, "follow symbolic links", "find . -type f"); ok {
		t.Errorf("Options() = %q, want no change for a negated description", got)
	}
}

func TestCommandDocsStoresDescriptionKeywords(t *testing.T) {
	doc := testCommandDoc(
		docs.Option{Long: "--sort", Description: "sort by file size, largest first"},
	)
	if got, want := doc.Flags[0].Keywords, []string{"sort", "size", "largest", "first"}; !reflect.DeepEqual(got, want) {
		t.Errorf("keywords = %v, want %v", got, want)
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
	var gotName string
	catalog := buildCatalog(context.Background(), xdg.Paths{}, []string{"go log"}, func(_ context.Context, _ xdg.Paths, base, sub string) (*docs.Docs, error) {
		return &docs.Docs{
			Name:    base + "-" + sub,
			Options: []docs.Option{{Long: "--json", Description: "print JSON"}},
		}, nil
	}, func(done, total int, name string) {
		gotDone, gotTotal, gotName = done, total, name
	}, func(n int) {
		captured = n
	})
	if len(catalog) != 1 {
		t.Fatalf("catalog = %+v, want one command", catalog)
	}
	if gotDone != 1 || gotTotal != 1 {
		t.Errorf("progress = %d/%d, want 1/1", gotDone, gotTotal)
	}
	if gotName != "go-log" {
		t.Errorf("progress name = %q, want the page that was read", gotName)
	}
	if captured != 1 {
		t.Errorf("captured = %d, want 1", captured)
	}
}

func TestBuildCatalogReportsPageWhenScanStarts(t *testing.T) {
	type report struct {
		done int
		name string
	}
	var mu sync.Mutex
	var reports []report
	buildCatalog(context.Background(), xdg.Paths{}, []string{"go log"}, func(_ context.Context, _ xdg.Paths, base, sub string) (*docs.Docs, error) {
		return &docs.Docs{
			Name:    base + "-" + sub,
			Options: []docs.Option{{Long: "--json", Description: "print JSON"}},
		}, nil
	}, func(done, total int, name string) {
		mu.Lock()
		reports = append(reports, report{done: done, name: name})
		mu.Unlock()
	}, func(int) {})
	want := []report{{done: 0, name: "go-log"}, {done: 1, name: "go-log"}}
	if !reflect.DeepEqual(reports, want) {
		t.Errorf("progress reports = %v, want the page before and after it is read %v", reports, want)
	}
}

func TestBuildCatalogUsesResolvedNameAndSkipsUnknownCommands(t *testing.T) {
	lookedUp := make(map[string]bool)
	var mu sync.Mutex
	catalog := buildCatalog(context.Background(), xdg.Paths{}, []string{
		"go log --oneline",
		"go log --graph",
		"go status",
		"not-a-real-command-xyz",
		"{{placeholder}}",
	}, func(_ context.Context, _ xdg.Paths, base, sub string) (*docs.Docs, error) {
		mu.Lock()
		lookedUp[base+" "+sub] = true
		mu.Unlock()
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

func TestPlausibleBaseForOSRecognizesWindowsNativeCommands(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"Get-ChildItem", true},
		{"Where-Object", true},
		{"dir", true},
		{"not-a-real-command-xyz", false},
	}
	for _, tt := range tests {
		if got := plausibleBaseForOS(tt.name, "windows"); got != tt.want {
			t.Errorf("plausibleBaseForOS(%q, windows) = %v, want %v", tt.name, got, tt.want)
		}
	}
	if plausibleBaseForOS("Get-ChildItem", "linux") {
		t.Error("plausibleBaseForOS(Get-ChildItem, linux) = true, want unchanged non-Windows behavior")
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
