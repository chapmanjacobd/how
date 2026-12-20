package app

import (
	"context"
	"fmt"
	"io"
	"sort"

	"github.com/chapmanjacobd/how/internal/command"
	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/fetch"
	"github.com/chapmanjacobd/how/internal/manifest"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// OpenOptions configures an App for one invocation. Progress callbacks are
// optional; interactive front ends set them when a terminal is attached.
type OpenOptions struct {
	Paths        xdg.Paths
	Version      string
	Err          io.Writer
	Progress     fetch.Progress
	DocsProgress DocsProgress
}

// Open loads configuration, applies environment overrides, and scans the
// installed commands once.
func Open(opts OpenOptions) (*App, error) {
	paths := opts.Paths
	if paths.ConfigHome == "" {
		paths = xdg.FromEnv()
	}
	cfg, err := config.Load(paths.ConfigFile())
	if err != nil {
		return nil, err
	}
	if err := config.ApplyEnv(&cfg); err != nil {
		return nil, err
	}
	installed := command.Scan()
	return &App{
		Paths:             paths,
		Config:            cfg,
		Err:               opts.Err,
		Version:           opts.Version,
		Progress:          opts.Progress,
		InstalledCommands: &installed,
		DocsProgress:      opts.DocsProgress,
	}, nil
}

// warn writes a "how: " prefixed notice to the app's error stream.
func (a *App) warn(msg string) {
	if a.Err != nil {
		fmt.Fprintln(a.Err, "how:", msg)
	}
}

// resolveLimit maps a requested result count to the number to return. Zero
// means the configured default; out-of-range counts are rejected.
func (a *App) resolveLimit(requested int) (int, error) {
	if requested < 0 || requested > config.MaxResults {
		return 0, fmt.Errorf("results must be between 0 and %d", config.MaxResults)
	}
	if requested == 0 {
		return a.Config.Results, nil
	}
	return requested, nil
}

// IndexOptions selects how the reference index is built.
type IndexOptions struct {
	// Rebuild ignores any cached index and fetches the pinned snapshots.
	Rebuild  bool
	TLDRDir  string
	CheatDir string
}

// IndexResult describes the index after Index runs.
type IndexResult struct {
	Path  string
	Count int
}

// Index reuses the cached reference index or rebuilds it. Local tldr or cheat
// checkouts always rebuild, because they replace the pinned snapshots.
func (a *App) Index(ctx context.Context, opts IndexOptions) (IndexResult, error) {
	local := opts.TLDRDir != "" || opts.CheatDir != ""
	if !opts.Rebuild && !local {
		idx, err := a.EnsureIndex(ctx, nil, false, "", "")
		if err != nil {
			return IndexResult{}, err
		}
		return IndexResult{Path: a.IndexFile(), Count: idx.Count()}, nil
	}
	if local {
		a.warn("local sources replace the cached index; run how index --rebuild to restore pinned snapshots")
	}
	path, count, err := a.BuildIndex(ctx, opts.TLDRDir, opts.CheatDir)
	if err != nil {
		return IndexResult{}, err
	}
	return IndexResult{Path: path, Count: count}, nil
}

// ModelInfo describes a built-in embedding model.
type ModelInfo struct {
	Name        string
	Description string
}

// ModelCatalog lists the built-in models sorted by name.
func ModelCatalog() []ModelInfo {
	catalog := make([]ModelInfo, 0, len(manifest.Models))
	for name, spec := range manifest.Models {
		catalog = append(catalog, ModelInfo{Name: name, Description: spec.Description})
	}
	sort.Slice(catalog, func(i, j int) bool { return catalog[i].Name < catalog[j].Name })
	return catalog
}

// ModelStatus summarizes the model that EnsureModelStatus made available.
type ModelStatus struct {
	Dir  string
	Rows int
	Dim  int
}

// EnsureModelStatus downloads the model if needed, then reports where it is
// and how large its embedding table is.
func (a *App) EnsureModelStatus(ctx context.Context, force bool) (ModelStatus, error) {
	m, err := a.EnsureModel(ctx, force)
	if err != nil {
		return ModelStatus{}, err
	}
	return ModelStatus{Dir: a.ModelDir(), Rows: m.Rows(), Dim: m.Dim()}, nil
}
