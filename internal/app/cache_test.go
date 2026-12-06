package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/manifest"
)

func TestIndexFileModel(t *testing.T) {
	tests := []struct {
		name  string
		file  string
		model string
		ok    bool
	}{
		{"current reference index", "reference-2321691b0b17-36bdb99dcfad-potion-base-8M-0123456789abcdef.idx", "potion-base-8M", true},
		{"index without a recipe fingerprint", "reference-2321691b0b17-36bdb99dcfad-potion-base-8M.idx", "potion-base-8M", true},
		{"legacy tldr index", "tldr-2321691b0b17-potion-base-8M.idx", "potion-base-8M", true},
		{"model name with hyphens", "reference-2321691b0b17-36bdb99dcfad-potion-retrieval-32M-0123456789abcdef.idx", "potion-retrieval-32M", true},
		{"unrelated file", "notes.txt", "", false},
		{"truncated reference name", "reference-broken.idx", "", false},
		{"truncated legacy name", "tldr-broken.idx", "", false},
		{"unknown prefix", "cache-reference-a-b-c.idx", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, ok := indexFileModel(tt.file)
			if ok != tt.ok || model != tt.model {
				t.Errorf("indexFileModel(%q) = (%q, %v), want (%q, %v)", tt.file, model, ok, tt.model, tt.ok)
			}
		})
	}
}

func TestPruneIndexDirKeepsCurrentAndOtherModels(t *testing.T) {
	dir := t.TempDir()
	files := map[string]bool{
		"reference-a-b-potion-base-8M-0123456789abcdef.idx":       true,
		"reference-c-d-potion-base-8M-fedcba9876543210.idx":       false,
		"reference-a-b-potion-base-8M.idx":                        false,
		"tldr-e-potion-base-8M.idx":                               false,
		"reference-c-d-potion-retrieval-32M-0123456789abcdef.idx": true,
		"reference-broken.idx":                                    true,
		"notes.txt":                                               true,
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	keep := "reference-a-b-potion-base-8M-0123456789abcdef.idx"
	pruneIndexDir(dir, keep, "potion-base-8M")

	for name, want := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if got := err == nil; got != want {
			t.Errorf("file %q exists = %v, want %v", name, got, want)
		}
	}
}

func TestPruneCachesLeavesConfiguredIndexAlone(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "reference-a-b-potion-base-8M.idx")
	old := filepath.Join(dir, "tldr-c-potion-base-8M.idx")
	for _, path := range []string{keep, old} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := &App{Config: config.Config{Index: keep}}
	a.pruneCaches(keep, false)

	if _, err := os.Stat(old); err != nil {
		t.Errorf("configured index directory was pruned: %v", err)
	}
}

func TestPruneSnapshotDirKeepsPinnedRevisions(t *testing.T) {
	dir := t.TempDir()
	currentTldr := snapshotFile("tldr", manifest.TldrSnapshot).Name
	currentCheat := snapshotFile("cheat", manifest.CheatSnapshot).Name
	files := map[string]bool{
		currentTldr:                      true,
		currentTldr + ".sha256":          true,
		currentCheat:                     true,
		currentCheat + ".sha256":         true,
		"tldr-oldrevision.tar.gz":        false,
		"tldr-oldrevision.tar.gz.sha256": false,
		"cheat-oldrevision.tar.gz":       false,
		"notes.txt":                      true,
		"tldr-not-an-archive.txt":        true,
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	pruneSnapshotDir(dir)

	for name, want := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if got := err == nil; got != want {
			t.Errorf("file %q exists = %v, want %v", name, got, want)
		}
	}
}
