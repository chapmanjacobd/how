package search

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/chapmanjacobd/how/internal/command"
	"github.com/chapmanjacobd/how/internal/index"
)

func testEntries() []index.Entry {
	return []index.Entry{
		{Title: "tar", Description: "Create an archive from a directory", Command: "tar czf archive.tar.gz directory", Platform: "common"},
		{Title: "tar", Description: "Extract an archive into a directory", Command: "tar xf archive.tar.gz -C directory", Platform: "common"},
		{Title: "ffmpeg", Description: "Convert a video to MP4", Command: "ffmpeg -i input.avi output.mp4", Platform: "common"},
		{Title: "ffmpeg", Description: "Extract audio from a video", Command: "ffmpeg -i video.mp4 -vn audio.mp3", Platform: "common"},
		{Title: "tail", Description: "Follow the contents of a log file", Command: "tail -f path/to/file.log", Platform: "common"},
		{Title: "du", Description: "Show the size of a directory", Command: "du -sh path/to/directory", Platform: "common"},
		{Title: "docker", Description: "List all containers", Command: "docker ps -a", Platform: "common"},
		{Title: "git reset", Description: "Undo the last commit keeping changes", Command: "git reset HEAD~1", Platform: "common"},
		{Title: "ls", Description: "List files in long format", Command: "ls -l", Platform: "linux"},
		{Title: "pbcopy", Description: "Copy text to the clipboard", Command: "pbcopy < file", Platform: "osx"},
	}
}

func newTestSearcher() *Searcher {
	return New(&index.Index{Entries: testEntries()}, nil, "linux")
}

func TestSearchRanksLexicalMatches(t *testing.T) {
	s := newTestSearcher()
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"archive", "create a tar archive from a directory", "tar czf archive.tar.gz directory"},
		{"extract", "extract a tar archive into a directory", "tar xf archive.tar.gz -C directory"},
		{"follow", "follow a log file", "tail -f path/to/file.log"},
		{"size", "show the size of a folder", "du -sh path/to/directory"},
		{"docker", "list docker containers", "docker ps -a"},
		{"undo", "undo the last git commit keeping changes", "git reset HEAD~1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if results[0].Entry.Command != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestSearchFiltersPlatform(t *testing.T) {
	s := newTestSearcher()
	results := s.Search("copy text to the clipboard", 5)
	for _, result := range results {
		if result.Entry.Platform == "osx" {
			t.Fatalf("linux search returned osx entry: %+v", result.Entry)
		}
	}

	osx := New(&index.Index{Entries: testEntries()}, nil, "osx")
	results = osx.Search("copy text to the clipboard", 1)
	if len(results) == 0 || results[0].Entry.Platform != "osx" {
		t.Fatalf("osx search top = %+v", results)
	}
}

func TestRandomFiltersEntries(t *testing.T) {
	entries := []index.Entry{
		{Title: "linux", Command: "linux-command", Platform: "linux"},
		{Title: "osx", Command: "osx-command", Platform: "osx"},
		{Title: "bash", Command: "bash-command", Shell: "bash"},
		{Title: "fish", Command: "fish-command", Shell: "fish"},
		{Title: "x11", Command: "x11-command", DisplayServer: "x11"},
		{Title: "wayland", Command: "wayland-command", DisplayServer: "wayland"},
		{Title: "common", Command: "common-command"},
		{Title: "unix", Command: "unix-command", Platform: "unix"},
	}
	idx := &index.Index{Entries: entries}
	tests := []struct {
		name          string
		platform      string
		shell         string
		displayServer string
		want          []string
	}{
		{
			name:          "linux bash x11",
			platform:      "linux",
			shell:         "bash",
			displayServer: "x11",
			want:          []string{"linux-command", "bash-command", "x11-command", "common-command", "unix-command"},
		},
		{
			name:          "osx fish wayland",
			platform:      "osx",
			shell:         "fish",
			displayServer: "wayland",
			want:          []string{"osx-command", "fish-command", "wayland-command", "common-command", "unix-command"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := Random(idx, tt.platform, tt.shell, tt.displayServer, len(entries))
			if len(results) != len(tt.want) {
				t.Fatalf("len(results) = %d, want %d", len(results), len(tt.want))
			}
			got := make(map[string]bool, len(results))
			for _, result := range results {
				got[result.Entry.Command] = true
			}
			for _, command := range tt.want {
				if !got[command] {
					t.Errorf("Random() missed %q; got %v", command, got)
				}
			}
		})
	}
}

func TestEntriesFiltersAndKeepsIndexOrder(t *testing.T) {
	entries := []index.Entry{
		{Title: "common", Command: "common-command"},
		{Title: "windows", Command: "windows-command", Platform: "windows"},
		{Title: "linux", Command: "linux-command", Platform: "linux"},
		{Title: "duplicate", Command: "common-command"},
		{Title: "fish", Command: "fish-command", Shell: "fish"},
		{Title: "bash", Command: "bash-command", Shell: "bash"},
		{Title: "empty", Command: "   "},
	}
	got := Entries(&index.Index{Entries: entries}, "linux", "bash", "common")
	want := []string{"common-command", "linux-command", "bash-command"}
	if len(got) != len(want) {
		t.Fatalf("Entries() returned %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Command != want[i] {
			t.Errorf("Entries()[%d] = %q, want %q", i, got[i].Command, want[i])
		}
	}
	if Entries(nil, "linux", "bash", "common") != nil {
		t.Error("Entries(nil) returned entries")
	}
}

func TestRandomLimitsAndDeduplicatesCommands(t *testing.T) {
	entries := []index.Entry{
		{Command: "same-command"},
		{Command: "same-command"},
		{Command: "one-command"},
		{Command: "two-command"},
	}
	results := Random(&index.Index{Entries: entries}, "linux", "bash", "common", 2)
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	seen := make(map[string]bool, len(results))
	for _, result := range results {
		if result.Entry.Command == "" {
			t.Error("Random() returned an empty command")
		}
		if seen[result.Entry.Command] {
			t.Errorf("Random() returned duplicate command %q", result.Entry.Command)
		}
		seen[result.Entry.Command] = true
	}
}

func TestSearchDeduplicatesCommands(t *testing.T) {
	entries := []index.Entry{
		{Title: "a", Description: "show disk usage", Command: "du -sh .", Platform: "common"},
		{Title: "b", Description: "show disk usage", Command: "du -sh .", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("show disk usage", 5)
	if len(results) != 1 {
		t.Errorf("len(results) = %d, want 1", len(results))
	}
}

func TestSearchPrefersExplicitCommandPrefix(t *testing.T) {
	entries := []index.Entry{
		{Title: "truncate", Description: "Empty a file without deleting it", Command: "truncate -s 0 file", Platform: "common"},
		{Title: "docker", Description: "List containers", Command: "docker ps -a", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("docker ps without truncating", 1)
	if len(results) == 0 || results[0].Entry.Command != "docker ps -a" {
		t.Errorf("Search() = %+v, want docker ps", results)
	}
}

func TestSearchPrefersInstalledCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	}
	dir := t.TempDir()
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	available := filepath.Join(dir, "beta"+extension)
	if err := os.WriteFile(available, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	entries := []index.Entry{
		{Title: "alpha", Description: "Convert a file", Command: "alpha {{path}}", Platform: "common"},
		{Title: "beta", Description: "Convert a file", Command: "beta {{path}}", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux").
		WithInstalled(command.ScanPath(dir))
	results := s.Search("convert a file", 1)
	if len(results) == 0 || results[0].Entry.Command != "beta {{path}}" {
		t.Errorf("Search() = %+v, want the installed command", results)
	}
}

func TestSearchPenalizesNegatedDescriptions(t *testing.T) {
	entries := []index.Entry{
		{Title: "cp", Description: "Copy files and directories", Command: "cp -a file dir", Platform: "common"},
		{Title: "kubectl cp", Description: "Copy a file to a pod without preserving ownership and permissions", Command: "kubectl cp file pod:/file --no-preserve", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("copy files preserving permissions", 1)
	if len(results) == 0 || results[0].Entry.Title != "cp" {
		t.Errorf("Search() = %+v, want cp", results)
	}
}

func TestSearchPrefersEntryThatCoversEveryRequestWord(t *testing.T) {
	entries := []index.Entry{
		{Title: "docker", Description: "Remove stopped containers", Command: "docker container prune", Platform: "common"},
		{Title: "docker", Description: "Show live container resource usage", Command: "docker stats", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("show docker container resource usage", 1)
	if len(results) == 0 || results[0].Entry.Command != "docker stats" {
		t.Errorf("Search() = %+v, want docker stats", results)
	}
}

func TestSearchPrefersCommonCommandsOnTies(t *testing.T) {
	entries := []index.Entry{
		{Title: "colorls", Description: "List all files, including hidden files", Command: "colorls --all", Platform: "common"},
		{Title: "ls", Description: "List all files, including hidden files", Command: "ls --all", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("list hidden files", 1)
	if len(results) == 0 || results[0].Entry.Title != "ls" {
		t.Errorf("Search() = %+v, want ls", results)
	}
}

func TestSearchPrefersEntryMatchingModifier(t *testing.T) {
	entries := []index.Entry{
		{Title: "ssh", Description: "Connect to a remote host over SSH", Command: "ssh {{user}}@{{host}}", Platform: "common"},
		{Title: "ssh", Description: "Connect to a remote host over SSH on a custom port", Command: "ssh -p {{port}} {{user}}@{{host}}", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("connect to a remote server over ssh with a port", 1)
	if len(results) == 0 || results[0].Entry.Command != "ssh -p {{port}} {{user}}@{{host}}" {
		t.Errorf("Search() = %+v, want the custom-port command", results)
	}
}

func TestSearchUsesFileExtensionHint(t *testing.T) {
	entries := []index.Entry{
		{Title: "tar", Description: "Extract a tar archive", Command: "tar xf {{path}}", Platform: "common"},
		{Title: "unzip", Description: "Extract a zip archive", Command: "unzip {{path}}", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("extract archive.tar", 1)
	if len(results) == 0 || results[0].Entry.Title != "tar" {
		t.Errorf("Search() = %+v, want tar", results)
	}
}

func TestSearchPrefersConversionDirection(t *testing.T) {
	entries := []index.Entry{
		{Title: "yq", Description: "Convert JSON to YAML", Command: "yq -P file", Platform: "common"},
		{Title: "yq", Description: "Convert YAML to JSON", Command: "yq -o=json file", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	tests := []struct {
		query string
		want  string
	}{
		{"convert yaml to json", "yq -o=json file"},
		{"convert json to yaml", "yq -P file"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 || results[0].Entry.Command != tt.want {
				t.Errorf("Search(%q) = %+v, want %q", tt.query, results, tt.want)
			}
		})
	}
}

func TestSearchPrefersProjectRecipes(t *testing.T) {
	entries := []index.Entry{
		{Title: "deploy", Description: "Deploy the service", Command: "kubectl apply -f deploy.yaml", Platform: "common", Recipe: true},
		{Title: "deploy", Description: "Deploy the service", Command: "make deploy", Platform: "common", Recipe: true, Project: true},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")
	results := s.Search("deploy the service", 1)
	if len(results) == 0 {
		t.Fatal("Search() returned no results")
	}
	if got, want := results[0].Entry.Command, "make deploy"; got != want {
		t.Errorf("Search() top = %q, want the project recipe %q", got, want)
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	s := newTestSearcher()
	if results := s.Search("   ", 3); len(results) != 0 {
		t.Errorf("Search(empty) = %v, want none", results)
	}
}

func TestHasRelevanceRequiresLexicalEvidenceOrAScoreFloor(t *testing.T) {
	tests := []struct {
		name        string
		lexical     float64
		semantic    float64
		coverage    int
		meaningful  int
		explicit    bool
		actionMatch bool
		want        bool
	}{
		{name: "no evidence", meaningful: 1},
		{name: "weak semantic score", semantic: semanticOnlyMinScore - 0.01, meaningful: 1},
		{name: "semantic score at floor", semantic: semanticOnlyMinScore, meaningful: 1, want: true},
		{name: "lexical evidence", lexical: 0.01, coverage: 1, meaningful: 1, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasRelevance(tt.lexical, tt.semantic, tt.coverage, tt.meaningful, tt.explicit, tt.actionMatch); got != tt.want {
				t.Errorf("hasRelevance(%v, %v, %d, %d, %v, %v) = %v, want %v",
					tt.lexical, tt.semantic, tt.coverage, tt.meaningful, tt.explicit, tt.actionMatch, got, tt.want)
			}
		})
	}
}

func TestSearchHandlesHugeLimitWithoutHugePreallocation(t *testing.T) {
	s := newTestSearcher()
	results := s.Search("follow a log file", 1<<30)
	if len(results) > len(testEntries()) {
		t.Errorf("len(results) = %d, want at most %d", len(results), len(testEntries()))
	}
}

func TestSearchRejectsQueriesWithoutEvidence(t *testing.T) {
	s := newTestSearcher()
	tests := []string{
		"xyzzy",
		"the",
		"123",
		"/tmp/foo",
		"tell me a joke",
		"!!!",
	}
	for _, query := range tests {
		t.Run(query, func(t *testing.T) {
			if results := s.Search(query, 5); len(results) != 0 {
				t.Errorf("Search(%q) = %+v, want no results", query, results)
			}
		})
	}
}
