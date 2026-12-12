package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/manifest"
	"github.com/chapmanjacobd/how/internal/model"
	"github.com/chapmanjacobd/how/internal/recipes"
	"github.com/chapmanjacobd/how/internal/search"
	"github.com/chapmanjacobd/how/internal/xdg"
)

func TestIndexUsable(t *testing.T) {
	tests := []struct {
		name string
		idx  *index.Index
		m    *model.Model
		want bool
	}{
		{"nil index", nil, nil, false},
		{"lexical accepts a full index", &index.Index{Dim: 2}, nil, true},
		{"empty index is not usable", &index.Index{}, &model.Model{}, false},
		{"semantic index with a different dimension is not usable", &index.Index{Dim: 2}, &model.Model{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := indexUsable(tt.idx, tt.m); got != tt.want {
				t.Errorf("indexUsable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDoctorReportsInvalidLocalState(t *testing.T) {
	paths := xdg.Paths{
		ConfigHome: t.TempDir(),
		DataHome:   t.TempDir(),
		CacheHome:  t.TempDir(),
	}
	modelDir := t.TempDir()
	for _, name := range []string{"model.safetensors", "tokenizer.json", "config.json"} {
		if err := os.WriteFile(filepath.Join(modelDir, name), []byte("invalid"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(t.TempDir(), "reference.idx")
	if err := os.WriteFile(indexFile, []byte("invalid"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := &App{
		Paths: paths,
		Config: config.Config{
			Model:    "custom",
			ModelDir: modelDir,
			Index:    indexFile,
		},
	}
	out := a.Doctor()
	if !strings.Contains(out, "model:         custom (invalid (") {
		t.Errorf("doctor model status =\n%s", out)
	}
	if !strings.Contains(out, "index:         invalid (") ||
		!strings.Contains(out, "not a how index") {
		t.Errorf("doctor index status =\n%s", out)
	}
}

func TestDoctorReportsMissingLocalState(t *testing.T) {
	a := &App{
		Paths: xdg.Paths{
			ConfigHome: t.TempDir(),
			DataHome:   t.TempDir(),
			CacheHome:  t.TempDir(),
		},
		Config: config.Config{
			Model:    "custom",
			ModelDir: filepath.Join(t.TempDir(), "missing-model"),
			Index:    filepath.Join(t.TempDir(), "missing.idx"),
		},
	}
	out := a.Doctor()
	if !strings.Contains(out, "model:         custom (not cached (missing") ||
		!strings.Contains(out, "index:         not cached (missing)") {
		t.Errorf("doctor missing status =\n%s", out)
	}
}

func TestNoMatchGuidanceDistinguishesFilterExhaustion(t *testing.T) {
	filtered := (&NoMatchError{
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "wayland",
		Diagnostics: search.SearchDiagnostics{
			TotalEntries:      10,
			CompatibleEntries: 0,
		},
	}).Guidance()
	if !strings.Contains(filtered, "active filters") ||
		!strings.Contains(filtered, "--platform") {
		t.Errorf("filter guidance = %q, want actionable filter recovery", filtered)
	}

	unmatched := (&NoMatchError{
		Diagnostics: search.SearchDiagnostics{
			TotalEntries:      10,
			CompatibleEntries: 10,
		},
	}).Guidance()
	if !strings.Contains(unmatched, "shorter description") ||
		strings.Contains(unmatched, "active filters") {
		t.Errorf("query guidance = %q, want no-match recovery", unmatched)
	}
}

func TestSearchFillsPlaceholdersFromCachedIndex(t *testing.T) {
	paths := xdg.Paths{
		ConfigHome: t.TempDir(),
		DataHome:   t.TempDir(),
		CacheHome:  t.TempDir(),
	}
	entries := []index.Entry{
		{
			Title:       "grep",
			Description: "Search for text in files recursively",
			Command:     "grep -rn -- {{pattern}} {{path}}",
			Platform:    "common",
			Recipe:      true,
		},
	}
	idx, err := index.Build(entries, testEmbedder{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	modelName := config.Default().Model
	if err := idx.Save(paths.IndexFile(manifest.IndexName(modelName))); err != nil {
		t.Fatal(err)
	}

	a := &App{
		Paths:  paths,
		Config: config.Config{Model: modelName},
		Err:    io.Discard,
	}
	results, err := a.Search(context.Background(), SearchOptions{
		Query:         `search for TODO in ./src`,
		Limit:         1,
		Lexical:       true,
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("Search() results = %d, want 1", len(results))
	}
	if got, want := results[0].Entry.Command, "grep -rn -- TODO {{path}}"; got != want {
		t.Errorf("Search() command = %q, want %q", got, want)
	}
}

func TestSearchUsesDocsCatalogForOptions(t *testing.T) {
	paths := xdg.Paths{
		ConfigHome: t.TempDir(),
		DataHome:   t.TempDir(),
		CacheHome:  t.TempDir(),
	}
	entries := []index.Entry{
		{
			Title:       "ls",
			Description: "list files",
			Command:     "ls -l",
			Platform:    "common",
			Recipe:      true,
		},
	}
	catalog := index.DocsCatalog{
		"ls": {
			Name:  "ls",
			Flags: []index.Flag{{Long: "--all", Short: "-a"}},
		},
	}
	idx, err := index.Build(entries, testEmbedder{}, "test", index.WithDocs(catalog))
	if err != nil {
		t.Fatal(err)
	}
	modelName := config.Default().Model
	if err := idx.Save(paths.IndexFile(manifest.IndexName(modelName))); err != nil {
		t.Fatal(err)
	}

	a := &App{
		Paths:  paths,
		Config: config.Config{Model: modelName},
		Err:    io.Discard,
	}
	results, err := a.Search(context.Background(), SearchOptions{
		Query:         "list hidden files",
		Limit:         1,
		Lexical:       true,
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := results[0].Entry.Command, "ls --all -l"; got != want {
		t.Errorf("Search() command = %q, want %q", got, want)
	}
	if !results[0].Generated {
		t.Error("Search() did not mark the documented option as generated")
	}
}

func TestSearchPrefersProjectRecipesInsideTheProject(t *testing.T) {
	global := []index.Entry{
		{
			Title:       "deploy",
			Description: "Deploy the service",
			Command:     "kubectl apply -f deploy.yaml",
			Platform:    "common",
			Recipe:      true,
		},
	}
	a := newCachedApp(t, global)

	project := t.TempDir()
	writeRecipeFile(t, filepath.Join(project, recipes.ProjectFileName), `[
		{
			"title": "deploy",
			"description": "Deploy the service",
			"command": "make deploy"
		}
	]`)
	other := t.TempDir()

	a.WorkDir = project
	inside, err := a.Search(context.Background(), projectSearchOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := inside[0].Entry.Command, "make deploy"; got != want {
		t.Errorf("inside project top = %q, want %q", got, want)
	}
	if !inside[0].Entry.Project {
		t.Error("inside project result is not marked as a project recipe")
	}

	a.WorkDir = other
	outside, err := a.Search(context.Background(), projectSearchOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := outside[0].Entry.Command, "kubectl apply -f deploy.yaml"; got != want {
		t.Errorf("outside project top = %q, want %q", got, want)
	}
}

func TestSearchIncludesUserWideRecipes(t *testing.T) {
	global := []index.Entry{
		{
			Title:       "deploy",
			Description: "Deploy the service",
			Command:     "kubectl apply -f deploy.yaml",
			Platform:    "common",
			Recipe:      true,
		},
	}
	a := newCachedApp(t, global)
	writeRecipeFile(t, a.Paths.UserRecipesFile(), `[
		{
			"title": "deploy",
			"description": "Deploy the service",
			"command": "make deploy"
		}
	]`)
	a.WorkDir = t.TempDir()

	results, err := a.Search(context.Background(), projectSearchOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := results[0].Entry.Command, "make deploy"; got != want {
		t.Errorf("top = %q, want the user-wide recipe %q", got, want)
	}
}

func TestSearchReportsMalformedProjectRecipes(t *testing.T) {
	a := newCachedApp(t, []index.Entry{
		{Title: "deploy", Description: "Deploy the service", Command: "make deploy", Platform: "common"},
	})
	project := t.TempDir()
	writeRecipeFile(t, filepath.Join(project, recipes.ProjectFileName), `[{"title": "Deploy"}]`)
	a.WorkDir = project

	_, err := a.Search(context.Background(), projectSearchOptions())
	if err == nil {
		t.Fatal("Search() error = nil, want a recipe error")
	}
	if !strings.Contains(err.Error(), recipes.ProjectFileName) {
		t.Errorf("Search() error = %q, want it to name the project recipe file", err)
	}
}

func TestRandomIncludesUserAndProjectRecipes(t *testing.T) {
	a := newCachedApp(t, []index.Entry{
		{Title: "build", Description: "Build the project", Command: "make build", Platform: "common"},
	})
	writeRecipeFile(t, a.Paths.UserRecipesFile(), `[
		{"title": "Test everything", "description": "Run every test", "command": "make test"}
	]`)
	project := t.TempDir()
	writeRecipeFile(t, filepath.Join(project, recipes.ProjectFileName), `[
		{"title": "Deploy", "description": "Deploy the project", "command": "make deploy"}
	]`)
	a.WorkDir = project

	results, err := a.Random(context.Background(), SearchOptions{
		Limit:         10,
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
	})
	if err != nil {
		t.Fatal(err)
	}
	commands := make(map[string]bool, len(results))
	for _, result := range results {
		commands[result.Entry.Command] = true
	}
	for _, want := range []string{"make build", "make test", "make deploy"} {
		if !commands[want] {
			t.Errorf("Random() missed %q; got %v", want, commands)
		}
	}
}

func newCachedApp(t *testing.T, entries []index.Entry) *App {
	t.Helper()
	paths := xdg.Paths{
		ConfigHome: t.TempDir(),
		DataHome:   t.TempDir(),
		CacheHome:  t.TempDir(),
	}
	idx, err := index.Build(entries, testEmbedder{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	modelName := config.Default().Model
	if err := idx.Save(paths.IndexFile(manifest.IndexName(modelName))); err != nil {
		t.Fatal(err)
	}
	return &App{
		Paths:  paths,
		Config: config.Config{Model: modelName},
		Err:    io.Discard,
	}
}

func writeRecipeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func projectSearchOptions() SearchOptions {
	return SearchOptions{
		Query:         "deploy the service",
		Limit:         1,
		Lexical:       true,
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
	}
}

type testEmbedder struct{}

func (testEmbedder) Dim() int { return 2 }

func (testEmbedder) EmbedInto(_ string, out []float32) {
	for i := range out {
		out[i] = 0
	}
	out[0] = 1
}

func TestSearchReturnsIndexError(t *testing.T) {
	a := &App{
		Paths: xdg.Paths{
			ConfigHome: t.TempDir(),
			DataHome:   t.TempDir(),
			CacheHome:  t.TempDir(),
		},
		Config: config.Config{
			Model:    "custom",
			ModelDir: t.TempDir(),
			Index:    filepath.Join(t.TempDir(), "missing.idx"),
		},
		Err: io.Discard,
	}

	results, err := a.Search(context.Background(), SearchOptions{
		Query:   "list files",
		Limit:   1,
		Lexical: true,
	})
	if err == nil {
		t.Fatal("Search() error = nil, want an index error")
	}
	if !strings.Contains(err.Error(), "reference index unavailable") {
		t.Errorf("Search() error = %q, want the index failure", err)
	}
	if strings.Contains(err.Error(), "no matching command") {
		t.Errorf("Search() error = %q, want the underlying index failure", err)
	}
	if len(results) != 0 {
		t.Errorf("Search() results = %d, want 0", len(results))
	}
}

func TestBrowseReturnsCompatibleEntriesAndUserRecipes(t *testing.T) {
	paths := xdg.Paths{
		ConfigHome: t.TempDir(),
		DataHome:   t.TempDir(),
		CacheHome:  t.TempDir(),
	}
	entries := []index.Entry{
		{Title: "linux", Description: "linux command", Command: "linux-command", Platform: "linux"},
		{Title: "windows", Description: "windows command", Command: "windows-command", Platform: "windows"},
		{Title: "common", Description: "common command", Command: "common-command", Platform: "common"},
	}
	idx, err := index.Build(entries, testEmbedder{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	modelName := config.Default().Model
	if err := idx.Save(paths.IndexFile(manifest.IndexName(modelName))); err != nil {
		t.Fatal(err)
	}

	userPath := paths.UserRecipesFile()
	if err := os.MkdirAll(filepath.Dir(userPath), 0o755); err != nil {
		t.Fatal(err)
	}
	userRecipes := `[{"title":"Deploy","description":"deploy the service","command":"make deploy"}]`
	if err := os.WriteFile(userPath, []byte(userRecipes), 0o644); err != nil {
		t.Fatal(err)
	}

	a := &App{
		Paths:  paths,
		Config: config.Config{Model: modelName},
		Err:    io.Discard,
	}
	result, err := a.Browse(context.Background(), BrowseOptions{
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
		All:           true,
	})
	if err != nil {
		t.Fatal(err)
	}
	commands := make([]string, 0, len(result.Entries))
	for _, entry := range result.Entries {
		commands = append(commands, entry.Command)
	}
	want := []string{"linux-command", "common-command", "make deploy"}
	if strings.Join(commands, ",") != strings.Join(want, ",") {
		t.Errorf("Browse() commands = %v, want %v", commands, want)
	}
	if result.Platform != "linux" || result.Shell != "bash" || result.DisplayServer != "common" {
		t.Errorf("Browse() filters = %s/%s/%s, want linux/bash/common",
			result.Platform, result.Shell, result.DisplayServer)
	}
}

func TestBrowseFiltersUnavailableCommandsUnlessAll(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	}
	dir := t.TempDir()
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	available := filepath.Join(dir, "available"+extension)
	if err := os.WriteFile(available, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	a := newCachedApp(t, []index.Entry{
		{Title: "available", Description: "Available command", Command: "available", Platform: "common"},
		{Title: "missing", Description: "Missing command", Command: "missing", Platform: "common"},
	})
	browse, err := a.Browse(context.Background(), BrowseOptions{
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(browse.Entries) != 1 || browse.Entries[0].Command != "available" {
		t.Errorf("Browse() entries = %+v, want only the installed command", browse.Entries)
	}

	all, err := a.Browse(context.Background(), BrowseOptions{
		Platform:      "linux",
		Shell:         "bash",
		DisplayServer: "common",
		All:           true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Entries) != 2 {
		t.Errorf("Browse(--all) entries = %+v, want all commands", all.Entries)
	}
}
