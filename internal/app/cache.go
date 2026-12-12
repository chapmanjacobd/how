package app

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/chapmanjacobd/how/internal/fetch"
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
	diagnostics := cacheDebugWriter(a.Err)
	pruneIndexDirWithDiagnostics(filepath.Dir(indexPath), keep, model, diagnostics)
	if pruneSnapshots {
		pruneSnapshotDirWithDiagnostics(a.Paths.CacheDir(), diagnostics)
	}
}

func cacheDebugWriter(errOut io.Writer) io.Writer {
	if os.Getenv("HOW_DEBUG") != "1" {
		return nil
	}
	return errOut
}

// manifestFilesCached reports whether every pinned file has the current
// downloader marker. A missing or legacy marker is deliberately not treated
// as a fast-path hit; the downloader can validate and rewrite it while the
// initialization lock is held.
func manifestFilesCached(dir string, files []fetch.File) bool {
	for _, file := range files {
		path := filepath.Join(dir, file.Name)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || (file.Size > 0 && info.Size() != file.Size) {
			return false
		}

		data, err := os.ReadFile(path + ".sha256")
		if err != nil {
			return false
		}
		var marker struct {
			Version int    `json:"version"`
			SHA256  string `json:"sha256"`
			Size    int64  `json:"size"`
			ModTime int64  `json:"mod_time"`
		}
		if err := json.Unmarshal(data, &marker); err != nil ||
			marker.Version != 1 ||
			!strings.EqualFold(marker.SHA256, file.SHA256) ||
			marker.Size != info.Size() ||
			marker.ModTime != info.ModTime().UnixNano() {
			return false
		}
	}
	return true
}

// pruneIndexDir removes rewritten or legacy indexes for one model. Indexes
// for other models and files this package does not recognize are kept.
func pruneIndexDir(dir, keep, model string) {
	pruneIndexDirWithDiagnostics(dir, keep, model, nil)
}

func pruneIndexDirWithDiagnostics(dir, keep, model string, diagnostics io.Writer) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		reportCacheReadDirError(diagnostics, "index", dir, err)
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
		path := filepath.Join(dir, entry.Name())
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			reportCacheDiagnostic(diagnostics, "remove index cache file %q: %v", path, err)
		}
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
		rest := strings.TrimPrefix(base, "reference-")
		// Skip the tldr and cheat revisions, then remove the trailing recipe
		// fingerprint when the index was built with one.
		for i := 0; i < 2; i++ {
			cut := strings.IndexByte(rest, '-')
			if cut < 0 {
				return "", false
			}
			rest = rest[cut+1:]
		}
		if rest == "" {
			return "", false
		}
		if cut := strings.LastIndexByte(rest, '-'); cut >= 0 && isFingerprint(rest[cut+1:]) {
			rest = rest[:cut]
		}
		return rest, rest != ""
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

func isFingerprint(value string) bool {
	if len(value) != 16 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// pruneSnapshotDir removes tldr and cheat archives for revisions other than
// the ones pinned in this build.
func pruneSnapshotDir(dir string) {
	pruneSnapshotDirWithDiagnostics(dir, nil)
}

func pruneSnapshotDirWithDiagnostics(dir string, diagnostics io.Writer) {
	keep := map[string]bool{
		snapshotFile("tldr", manifest.TldrSnapshot).Name:               true,
		snapshotFile("tldr", manifest.TldrSnapshot).Name + ".sha256":   true,
		snapshotFile("cheat", manifest.CheatSnapshot).Name:             true,
		snapshotFile("cheat", manifest.CheatSnapshot).Name + ".sha256": true,
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		reportCacheReadDirError(diagnostics, "snapshot", dir, err)
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || keep[name] || !snapshotName(name) {
			continue
		}
		path := filepath.Join(dir, name)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			reportCacheDiagnostic(diagnostics, "remove snapshot cache file %q: %v", path, err)
		}
	}
}

func reportCacheReadDirError(out io.Writer, kind, dir string, err error) {
	if os.IsNotExist(err) {
		if _, statErr := os.Stat(dir); statErr != nil && os.IsNotExist(statErr) {
			return
		}
	}
	reportCacheDiagnostic(out, "read %s cache directory %q: %v", kind, dir, err)
}

func reportCacheDiagnostic(out io.Writer, format string, args ...any) {
	if out == nil {
		return
	}
	_, _ = fmt.Fprintf(out, "how: debug: cache cleanup: "+format+"\n", args...)
}

func snapshotName(name string) bool {
	base := strings.TrimSuffix(name, ".sha256")
	if !strings.HasSuffix(base, ".tar.gz") {
		return false
	}
	return strings.HasPrefix(base, "tldr-") || strings.HasPrefix(base, "cheat-")
}
