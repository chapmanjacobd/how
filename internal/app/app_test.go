package app

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/manifest"
	"github.com/chapmanjacobd/how/internal/model"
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
