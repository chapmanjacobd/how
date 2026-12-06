// Package app ties configuration, downloads, the reference tables, and search
// together.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/chapmanjacobd/how/internal/cheat"
	"github.com/chapmanjacobd/how/internal/compose"
	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/fetch"
	"github.com/chapmanjacobd/how/internal/fill"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/manifest"
	"github.com/chapmanjacobd/how/internal/model"
	"github.com/chapmanjacobd/how/internal/recipes"
	"github.com/chapmanjacobd/how/internal/search"
	"github.com/chapmanjacobd/how/internal/tldr"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// ErrNotCached means the requested data is not available locally.
var ErrNotCached = errors.New("not cached")

// App is one invocation of how.
type App struct {
	Paths    xdg.Paths
	Config   config.Config
	Err      io.Writer
	Version  string
	Progress fetch.Progress
}

// SearchOptions controls one query.
type SearchOptions struct {
	Query    string
	Limit    int
	Lexical  bool
	Offline  bool
	Platform string
	Verbose  bool
}

// ModelDir returns the resolved model directory.
func (a *App) ModelDir() string {
	if a.Config.ModelDir != "" {
		return config.ResolvePath(a.Config.ModelDir, a.Paths.DataDir())
	}
	return a.Paths.ModelDir(a.Config.Model)
}

// IndexFile returns the resolved reference index path.
func (a *App) IndexFile() string {
	if a.Config.Index != "" {
		return config.ResolvePath(a.Config.Index, a.Paths.DataDir())
	}
	return a.Paths.IndexFile(manifest.IndexName(a.Config.Model))
}

// EnsureModel loads the configured model, downloading it when allowed.
func (a *App) EnsureModel(ctx context.Context, allowDownload, force bool) (*model.Model, error) {
	dir := a.ModelDir()
	if !force {
		if m, err := model.LoadDir(dir); err == nil {
			return m, nil
		}
	}
	if !allowDownload {
		return nil, ErrNotCached
	}

	spec, ok := manifest.ModelByName(a.Config.Model)
	if !ok {
		return nil, fmt.Errorf("unknown model %q; set model_dir in %s to use a custom Model2Vec model", a.Config.Model, a.Paths.ConfigFile())
	}
	downloader := a.downloader()
	for _, file := range spec.Files {
		if _, err := downloader.Ensure(ctx, dir, file, force); err != nil {
			return nil, err
		}
	}
	return model.LoadDir(dir)
}

// EnsureIndex loads the reference index, building it when needed. Recipes are
// always included; tldr and cheat entries are added when their snapshots are
// available or downloadable. A nil model builds an entries-only index that
// still supports lexical search.
func (a *App) EnsureIndex(ctx context.Context, m *model.Model, allowDownload, force bool, tldrDir, cheatDir string) (*index.Index, error) {
	path := a.IndexFile()
	if !force && tldrDir == "" && cheatDir == "" {
		if idx, err := index.Load(path); err == nil &&
			indexUsable(idx, m, allowDownload) &&
			(idx.Reference || !a.snapshotsReady(allowDownload)) {
			return idx, nil
		}
	}

	recipeEntries, err := recipes.Load()
	if err != nil {
		return nil, err
	}

	var tldrEntries, cheatEntries []index.Entry
	source := []string{"recipes"}
	tldrIncluded, cheatIncluded := false, false
	if tldrDir != "" {
		tldrEntries, err = tldr.EntriesFromDir(tldrDir, manifest.AllPlatforms())
		if err != nil {
			return nil, err
		}
		source = append(source, "tldr at "+tldrDir)
		tldrIncluded = true
	} else if archive, err := a.ensureSnapshot(ctx, "tldr", manifest.TldrSnapshot, allowDownload); err == nil {
		tldrEntries, err = readTldrArchive(archive)
		if err != nil {
			return nil, err
		}
		source = append(source, "tldr@"+manifest.ShortRevision(manifest.TldrSnapshot.Revision))
		tldrIncluded = true
	} else if !errors.Is(err, ErrNotCached) {
		return nil, err
	}

	if cheatDir != "" {
		cheatEntries, err = cheat.EntriesFromDir(cheatDir)
		if err != nil {
			return nil, err
		}
		source = append(source, "cheat at "+cheatDir)
		cheatIncluded = true
	} else if archive, err := a.ensureSnapshot(ctx, "cheat", manifest.CheatSnapshot, allowDownload); err == nil {
		cheatEntries, err = readCheatArchive(archive)
		if err != nil {
			return nil, err
		}
		source = append(source, "cheat@"+manifest.ShortRevision(manifest.CheatSnapshot.Revision))
		cheatIncluded = true
	} else if !errors.Is(err, ErrNotCached) {
		return nil, err
	}

	// Dedupe the reference sources, then append recipes. Recipes intentionally
	// contain a few overlapping commands with different descriptions, and the
	// result stage still removes duplicate commands.
	entries := index.Dedupe(append(tldrEntries, cheatEntries...))
	entries = append(entries, recipeEntries...)
	if len(entries) == 0 {
		return nil, errors.New("no reference entries found")
	}

	var embedder index.Embedder
	if m != nil {
		embedder = m
	}
	idx, err := index.Build(entries, embedder, strings.Join(source, "+"))
	if err != nil {
		return nil, err
	}
	idx.Reference = tldrIncluded && cheatIncluded
	if err := idx.Save(path); err != nil {
		return nil, err
	}
	return idx, nil
}

func readTldrArchive(path string) (entries []index.Entry, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	return tldr.EntriesFromArchive(f, manifest.AllPlatforms())
}

func readCheatArchive(path string) (entries []index.Entry, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	return cheat.EntriesFromArchive(f)
}

func (a *App) ensureSnapshot(ctx context.Context, name string, snapshot manifest.Snapshot, allowDownload bool) (string, error) {
	file := snapshotFile(name, snapshot)
	downloader := a.downloader()
	if !allowDownload {
		if path, ok := downloader.Cached(a.Paths.CacheDir(), file); ok {
			return path, nil
		}
		return "", ErrNotCached
	}
	return downloader.Ensure(ctx, a.Paths.CacheDir(), file, false)
}

func snapshotFile(name string, snapshot manifest.Snapshot) fetch.File {
	return fetch.File{
		Name:   name + "-" + manifest.ShortRevision(snapshot.Revision) + ".tar.gz",
		URL:    snapshot.URL,
		SHA256: snapshot.SHA256,
		Size:   snapshot.Size,
	}
}

func (a *App) snapshotsReady(allowDownload bool) bool {
	if allowDownload {
		return true
	}
	downloader := a.downloader()
	_, tldrReady := downloader.Cached(a.Paths.CacheDir(), snapshotFile("tldr", manifest.TldrSnapshot))
	_, cheatReady := downloader.Cached(a.Paths.CacheDir(), snapshotFile("cheat", manifest.CheatSnapshot))
	return tldrReady && cheatReady
}

// indexUsable reports whether a cached index can serve this request without a
// rebuild. Offline callers accept whatever is cached; the caller then disables
// semantic ranking when the index does not match the model.
func indexUsable(idx *index.Index, m *model.Model, allowDownload bool) bool {
	if idx == nil {
		return false
	}
	if m == nil {
		return true
	}
	if !indexMatchesModel(idx, m) {
		// Upgrade an entries-only index, or replace vectors from another
		// model, even when downloads are disabled: the cached snapshots and
		// the already-loaded model are enough.
		return false
	}
	return !allowDownload || idx.Reference
}

func indexMatchesModel(idx *index.Index, m *model.Model) bool {
	if idx == nil || m == nil || idx.Dim == 0 || idx.Dim != m.Dim() {
		return false
	}
	if idx.ModelFingerprint != "" && m.Fingerprint() != "" && idx.ModelFingerprint != m.Fingerprint() {
		return false
	}
	return true
}

// BuildIndex rebuilds the reference index from the pinned snapshots or local
// tldr and cheat checkouts.
func (a *App) BuildIndex(ctx context.Context, tldrDir, cheatDir string) (string, int, error) {
	m, err := a.EnsureModel(ctx, true, false)
	if err != nil {
		return "", 0, err
	}
	idx, err := a.EnsureIndex(ctx, m, true, true, tldrDir, cheatDir)
	if err != nil {
		return "", 0, err
	}
	return a.IndexFile(), idx.Count(), nil
}

// Search runs a query and returns ranked, placeholder-filled commands.
func (a *App) Search(ctx context.Context, opts SearchOptions) ([]search.Result, error) {
	allowDownload := !opts.Offline
	platform := opts.Platform
	if platform == "" || platform == "auto" {
		platform = config.ResolvePlatform(a.Config.Platform)
	}
	if err := config.ValidatePlatform(platform); err != nil {
		return nil, err
	}

	var warnings []string
	var m *model.Model
	if !opts.Lexical {
		loaded, err := a.EnsureModel(ctx, allowDownload, false)
		if err == nil {
			m = loaded
		} else if !errors.Is(err, ErrNotCached) {
			warnings = append(warnings, "model unavailable: "+err.Error())
		}
	}

	var referenceIndex *index.Index
	if idx, err := a.EnsureIndex(ctx, m, allowDownload, false, "", ""); err == nil {
		referenceIndex = idx
	} else if !errors.Is(err, ErrNotCached) {
		warnings = append(warnings, "reference index unavailable: "+err.Error())
	}
	if referenceIndex != nil && !indexMatchesModel(referenceIndex, m) {
		// The cached index came from another model or is entries-only. Use the
		// lexical half rather than mixing incompatible vectors.
		m = nil
	}

	if opts.Verbose || allowDownload {
		for _, warning := range warnings {
			if _, err := fmt.Fprintln(a.Err, "how:", warning); err != nil {
				return nil, err
			}
		}
	}

	engine := search.New(referenceIndex, m, platform)
	results := engine.Search(opts.Query, opts.Limit)
	if len(results) == 0 {
		return nil, errors.New("no matching command")
	}
	for i := range results {
		command := fill.Fill(results[i].Entry.Command, opts.Query)
		if generated, ok := compose.Command(opts.Query, index.Entry{Command: command}); ok {
			command = generated
			results[i].Generated = true
		}
		if generated, ok := compose.Options(opts.Query, command); ok {
			command = generated
			results[i].Generated = true
		}
		results[i].Entry.Command = command
	}
	return results, nil
}

func (a *App) downloader() *fetch.Downloader {
	d := fetch.New()
	d.UserAgent = "how/" + a.Version
	d.Progress = a.Progress
	return d
}

// Doctor returns a human-readable status report.
func (a *App) Doctor() string {
	modelDir := a.ModelDir()
	indexFile := a.IndexFile()
	modelCached := allFilesExist(modelDir, "model.safetensors", "tokenizer.json", "config.json")
	indexCached := fileExists(indexFile)
	recipeEntries, _ := recipes.Load()

	var b []byte
	add := func(format string, args ...any) {
		b = append(b, []byte(fmt.Sprintf(format, args...))...)
	}
	add("how %s\n", a.Version)
	add("os/arch:       %s/%s\n", runtime.GOOS, runtime.GOARCH)
	add("config:        %s\n", a.Paths.ConfigFile())
	add("data:          %s\n", a.Paths.DataDir())
	add("cache:         %s\n", a.Paths.CacheDir())
	add("model:         %s (%s)\n", a.Config.Model, cachedLabel(modelCached))
	add("model dir:     %s\n", modelDir)
	add("index:         %s\n", cachedLabel(indexCached))
	add("index file:    %s\n", indexFile)
	if idx, err := index.Load(indexFile); err == nil {
		add("index entries: %d\n", idx.Count())
		add("index source:  %s\n", idx.Source)
		add("index built:   %s\n", idx.BuiltAt.UTC().Format(time.RFC3339))
	}
	add("tldr snapshot:  %s\n", manifest.TldrSnapshot.Revision)
	add("cheat snapshot: %s\n", manifest.CheatSnapshot.Revision)
	add("recipes:       %d\n", len(recipeEntries))
	add("platform:      %s\n", config.ResolvePlatform(a.Config.Platform))
	return string(b)
}

func cachedLabel(ok bool) string {
	if ok {
		return "cached"
	}
	return "not cached"
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func allFilesExist(dir string, names ...string) bool {
	for _, name := range names {
		if !fileExists(filepath.Join(dir, name)) {
			return false
		}
	}
	return true
}
