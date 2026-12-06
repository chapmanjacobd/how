package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/recipes"
	"github.com/chapmanjacobd/how/internal/xdg"
)

func TestEnsureIndexBuildsEntriesOnlyFromLocalSources(t *testing.T) {
	root := t.TempDir()
	tldrDir := filepath.Join(root, "tldr")
	cheatDir := filepath.Join(root, "cheat")
	mustWrite := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(filepath.Join(tldrDir, "pages", "common", "tar.md"), "# tar\n\n- Extract an archive:\n\n`tar xf {{path/to/archive.tar}}`\n")
	mustWrite(filepath.Join(cheatDir, "widget"), "# List widgets:\nwidget list\n")

	paths := xdg.Paths{
		ConfigHome: filepath.Join(root, "config"),
		DataHome:   filepath.Join(root, "data"),
		CacheHome:  filepath.Join(root, "cache"),
	}
	a := &App{Paths: paths, Config: config.Default(), Err: io.Discard, Version: "test"}

	idx, err := a.EnsureIndex(context.Background(), nil, false, true, tldrDir, cheatDir)
	if err != nil {
		t.Fatalf("EnsureIndex() error = %v", err)
	}
	if idx.Dim != 0 {
		t.Errorf("Dim = %d, want 0 for a lexical-only build", idx.Dim)
	}
	if !idx.Reference {
		t.Error("Reference = false, want true")
	}

	recipeEntries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	if idx.Count() < len(recipeEntries)+2 {
		t.Errorf("Count() = %d, want at least %d", idx.Count(), len(recipeEntries)+2)
	}
	if _, err := os.Stat(a.IndexFile()); err != nil {
		t.Errorf("index was not saved: %v", err)
	}
}
