package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/chapmanjacobd/how/internal/manifest"
)

// pruneCaches removes cache files that this version can no longer use. It
// only touches the default index and snapshot locations; a user-configured
// index path is left alone.
func (a *App) pruneCaches(indexPath string, pruneSnapshots bool) {
	if a.Config.Index != "" {
		return
	}
	keep := filepath.Base(indexPath)
	model, ok := indexFileModel(keep)
	if !ok {
		return
	}
	pruneIndexDir(filepath.Dir(indexPath), keep, model)
	if pruneSnapshots {
		pruneSnapshotDir(a.Paths.CacheDir())
	}
}

// pruneIndexDir removes rewritten or legacy indexes for one model. Indexes
// for other models and files this package does not recognize are kept.
func pruneIndexDir(dir, keep, model string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == keep {
			continue
		}
		entryModel, ok := indexFileModel(entry.Name())
		if !ok || entryModel != model {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}

// indexFileModel extracts the model suffix from an index file name. It
// understands the current reference-<tldr>-<cheat>-<model>.idx name and the
// legacy tldr-<tldr>-<model>.idx name.
func indexFileModel(name string) (string, bool) {
	base, ok := strings.CutSuffix(name, ".idx")
	if !ok {
		return "", false
	}
	switch {
	case strings.HasPrefix(base, "reference-"):
		parts := strings.SplitN(strings.TrimPrefix(base, "reference-"), "-", 3)
		if len(parts) != 3 {
			return "", false
		}
		return parts[2], true
	case strings.HasPrefix(base, "tldr-"):
		parts := strings.SplitN(strings.TrimPrefix(base, "tldr-"), "-", 2)
		if len(parts) != 2 {
			return "", false
		}
		return parts[1], true
	default:
		return "", false
	}
}

// pruneSnapshotDir removes tldr and cheat archives for revisions other than
// the ones pinned in this build.
func pruneSnapshotDir(dir string) {
	keep := map[string]bool{
		snapshotFile("tldr", manifest.TldrSnapshot).Name:               true,
		snapshotFile("tldr", manifest.TldrSnapshot).Name + ".sha256":   true,
		snapshotFile("cheat", manifest.CheatSnapshot).Name:             true,
		snapshotFile("cheat", manifest.CheatSnapshot).Name + ".sha256": true,
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || keep[name] || !snapshotName(name) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

func snapshotName(name string) bool {
	base := strings.TrimSuffix(name, ".sha256")
	if !strings.HasSuffix(base, ".tar.gz") {
		return false
	}
	return strings.HasPrefix(base, "tldr-") || strings.HasPrefix(base, "cheat-")
}
