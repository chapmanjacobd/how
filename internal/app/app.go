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
	"github.com/chapmanjacobd/how/internal/command"
	"github.com/chapmanjacobd/how/internal/compose"
	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/display"
	"github.com/chapmanjacobd/how/internal/fetch"
	"github.com/chapmanjacobd/how/internal/fill"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/manifest"
	"github.com/chapmanjacobd/how/internal/model"
	"github.com/chapmanjacobd/how/internal/recipes"
	"github.com/chapmanjacobd/how/internal/search"
	"github.com/chapmanjacobd/how/internal/shell"
	"github.com/chapmanjacobd/how/internal/tldr"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// App is one invocation of how.
type App struct {
	Paths    xdg.Paths
	Config   config.Config
	Err      io.Writer
	Version  string
	Progress fetch.Progress
	// InstalledCommands is scanned from the environment once when the app is
	// created. A nil value is populated lazily for callers that construct App
	// directly.
	InstalledCommands *command.Set
	// WorkDir is the directory searched for a project recipe file. An empty
	// value means the process working directory.
	WorkDir string
	// DocsProgress reports local documentation capture during index building.
	// Both callbacks are optional.
	DocsProgress DocsProgress
}

// DocsProgress reports index-time documentation capture. Begin runs before
// capture starts and reports whether no cached index existed, so the CLI can
// explain the one-time work. Update runs when a command starts and when it
// finishes, naming the page or completion being read; Finish runs once with the
// number of commands captured.
type DocsProgress struct {
	Begin  func(firstRun bool)
	Update func(done, total int, name string)
	Finish func(captured int)
}

// SearchOptions controls one query.
type SearchOptions struct {
	Query    string
	Limit    int
	Lexical  bool
	Platform string
	Shell    string
	// DisplayServer overrides the detected display environment.
	DisplayServer string
}

// NoMatchError reports a query that produced no relevant command.
// Diagnostics distinguish a filter-only exhaustion from a query with no
// relevant match while preserving the historical error text.
type NoMatchError struct {
	Platform      string
	Shell         string
	DisplayServer string
	Diagnostics   search.SearchDiagnostics
}

func (e *NoMatchError) Error() string {
	return "no matching command"
}

// Guidance gives a short, actionable recovery hint for an empty query result.
func (e *NoMatchError) Guidance() string {
	if e.Diagnostics.TotalEntries > 0 && e.Diagnostics.CompatibleEntries == 0 {
		return fmt.Sprintf(
			"no compatible commands match the active filters (platform=%s, shell=%s, display-server=%s); try relaxing --platform, --shell, or --display-server",
			e.Platform, e.Shell, e.DisplayServer,
		)
	}
	return "no relevant command found; try a shorter description or different wording"
}

// ModelDir returns the resolved model directory.
func (a *App) ModelDir() string {
	if a.Config.ModelDir != "" {
		return config.ResolvePath(a.Config.ModelDir, a.Paths.DataDir())
	}
	return a.Paths.ModelDir(a.Config.Model)
}

func (a *App) initializationLockPath() string {
	return filepath.Join(a.Paths.CacheDir(), "initialization.lock")
}

// IndexFile returns the resolved reference index path.
func (a *App) IndexFile() string {
	if a.Config.Index != "" {
		return config.ResolvePath(a.Config.Index, a.Paths.DataDir())
	}
	return a.Paths.IndexFile(manifest.IndexName(a.Config.Model))
}

// EnsureModel loads the configured model, downloading it when missing.
func (a *App) EnsureModel(ctx context.Context, force bool) (*model.Model, error) {
	dir := a.ModelDir()
	_, builtIn := manifest.ModelByName(a.Config.Model)
	useManifest := a.Config.ModelDir == "" && builtIn
	if !force && !useManifest {
		if m, err := model.LoadDir(dir); err == nil {
			return m, nil
		}
	}

	spec, ok := manifest.ModelByName(a.Config.Model)
	if !ok {
		return nil, fmt.Errorf("unknown model %q; set model_dir in %s to use a custom Model2Vec model", a.Config.Model, a.Paths.ConfigFile())
	}

	cached := func() (*model.Model, bool) {
		if force || (useManifest && !manifestFilesCached(dir, spec.Files)) {
			return nil, false
		}
		m, err := model.LoadDir(dir)
		return m, err == nil
	}
	initialize := func() (*model.Model, error) {
		return a.ensureModelFiles(ctx, dir, spec, force)
	}
	return withInitializationLock(ctx, a.initializationLockPath(), cached, initialize)
}

func (a *App) ensureModelFiles(ctx context.Context, dir string, spec manifest.Model, force bool) (*model.Model, error) {
	downloader := a.downloader()
	for _, file := range spec.Files {
		if _, err := downloader.Ensure(ctx, dir, file, force); err != nil {
			return nil, err
		}
	}
	return model.LoadDir(dir)
}

// EnsureIndex loads the reference index, building the complete index when
// needed. Recipes are always included. A nil model is loaded only when a build
// is required, so cached lexical queries do not need the model.
func (a *App) EnsureIndex(ctx context.Context, m *model.Model, force bool, tldrDir, cheatDir string) (*index.Index, error) {
	path := a.IndexFile()
	cached := func() (*index.Index, bool) {
		if force || tldrDir != "" || cheatDir != "" {
			return nil, false
		}
		loadIndex := index.Load
		if m == nil {
			// Lexical searches and status commands do not read vectors.
			loadIndex = index.LoadMetadata
		}
		if idx, err := loadIndex(path); err == nil && indexUsable(idx, m) {
			a.pruneCaches(path, true)
			return idx, true
		}
		return nil, false
	}

	initialize := func() (*index.Index, error) {
		if m == nil {
			loaded, err := a.ensureModelForInitialization(ctx)
			if err != nil {
				return nil, err
			}
			m = loaded
		}

		recipeEntries, err := recipes.Load()
		if err != nil {
			return nil, err
		}

		var tldrEntries, cheatEntries []index.Entry
		source := []string{"recipes"}
		if tldrDir != "" {
			tldrEntries, err = tldr.EntriesFromDir(tldrDir, manifest.AllPlatforms())
			if err != nil {
				return nil, err
			}
			source = append(source, "tldr at "+tldrDir)
		} else {
			archive, err := a.ensureSnapshot(ctx, "tldr", manifest.TldrSnapshot)
			if err != nil {
				return nil, err
			}
			tldrEntries, err = readTldrArchive(archive)
			if err != nil {
				return nil, err
			}
			source = append(source, "tldr@"+manifest.ShortRevision(manifest.TldrSnapshot.Revision))
		}

		if cheatDir != "" {
			cheatEntries, err = cheat.EntriesFromDir(cheatDir)
			if err != nil {
				return nil, err
			}
			source = append(source, "cheat at "+cheatDir)
		} else {
			archive, err := a.ensureSnapshot(ctx, "cheat", manifest.CheatSnapshot)
			if err != nil {
				return nil, err
			}
			cheatEntries, err = readCheatArchive(archive)
			if err != nil {
				return nil, err
			}
			source = append(source, "cheat@"+manifest.ShortRevision(manifest.CheatSnapshot.Revision))
		}

		// Dedupe the reference sources, then append recipes. Recipes intentionally
		// contain a few overlapping commands with different descriptions, and the
		// result stage still removes duplicate commands.
		entries := index.Dedupe(append(tldrEntries, cheatEntries...))
		entries = append(entries, recipeEntries...)
		if len(entries) == 0 {
			return nil, errors.New("no reference entries found")
		}

		if a.DocsProgress.Begin != nil {
			a.DocsProgress.Begin(!fileExists(path))
		}
		catalogCtx, cancelCatalog := context.WithTimeout(ctx, catalogBuildBudget)
		catalog := compose.BuildCatalog(catalogCtx, a.Paths, entryCommandsByPriority(entries), a.DocsProgress.Update, a.DocsProgress.Finish)
		cancelCatalog()
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		idx, err := index.Build(entries, m, strings.Join(source, "+"), index.WithDocs(catalog))
		if err != nil {
			return nil, err
		}
		if err := idx.Save(path); err != nil {
			return nil, err
		}
		a.pruneCaches(path, tldrDir == "" && cheatDir == "")
		return idx, nil
	}

	return withInitializationLock(ctx, a.initializationLockPath(), cached, initialize)
}

func (a *App) ensureModelForInitialization(ctx context.Context) (*model.Model, error) {
	dir := a.ModelDir()
	_, builtIn := manifest.ModelByName(a.Config.Model)
	useManifest := a.Config.ModelDir == "" && builtIn
	if !useManifest {
		if m, err := model.LoadDir(dir); err == nil {
			return m, nil
		}
	}
	spec, ok := manifest.ModelByName(a.Config.Model)
	if !ok {
		return nil, fmt.Errorf("unknown model %q; set model_dir in %s to use a custom Model2Vec model", a.Config.Model, a.Paths.ConfigFile())
	}
	return a.ensureModelFiles(ctx, dir, spec, false)
}

// catalogBuildBudget is a safety limit for local documentation capture. It is
// generous because rendering man pages is the dominant cost of an index build;
// progress is reported while it runs.
const catalogBuildBudget = 10 * time.Minute

// entryCommandsByPriority returns command text for every entry, with recipes
// first so a time-limited catalog build covers the most common requests.
func entryCommandsByPriority(entries []index.Entry) []string {
	commands := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Recipe {
			commands = append(commands, entry.Command)
		}
	}
	for _, entry := range entries {
		if !entry.Recipe {
			commands = append(commands, entry.Command)
		}
	}
	return commands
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

func (a *App) ensureSnapshot(ctx context.Context, name string, snapshot manifest.Snapshot) (string, error) {
	return a.downloader().Ensure(ctx, a.Paths.CacheDir(), snapshotFile(name, snapshot), false)
}

func snapshotFile(name string, snapshot manifest.Snapshot) fetch.File {
	return fetch.File{
		Name:   name + "-" + manifest.ShortRevision(snapshot.Revision) + ".tar.gz",
		URL:    snapshot.URL,
		SHA256: snapshot.SHA256,
		Size:   snapshot.Size,
	}
}

// indexUsable reports whether a cached index can serve this request without a
// rebuild. Lexical queries accept any valid index; semantic queries require the
// vectors to match the loaded model.
func indexUsable(idx *index.Index, m *model.Model) bool {
	if idx == nil {
		return false
	}
	if m == nil {
		return true
	}
	return indexMatchesModel(idx, m)
}

func indexMatchesModel(idx *index.Index, m *model.Model) bool {
	if idx == nil || m == nil || idx.Dim <= 0 || idx.Dim != m.Dim() {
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
	idx, err := a.EnsureIndex(ctx, nil, true, tldrDir, cheatDir)
	if err != nil {
		return "", 0, err
	}
	return a.IndexFile(), idx.Count(), nil
}

// resolveFilters applies the configured defaults to the platform, shell, and
// display environment, then validates the result.
func (a *App) resolveFilters(opts SearchOptions) (platform, shellName, displayServer string, err error) {
	platform = opts.Platform
	if platform == "" || platform == "auto" {
		platform = config.ResolvePlatform(a.Config.Platform)
	}
	if err := config.ValidatePlatform(platform); err != nil {
		return "", "", "", err
	}
	shellName = opts.Shell
	if shellName == "" || shellName == "auto" {
		shellName = shell.DetectFamily()
	}
	displayServer = opts.DisplayServer
	if displayServer == "" || displayServer == "auto" {
		displayServer = display.Detect()
	}
	if err := display.Validate(displayServer); err != nil {
		return "", "", "", err
	}
	return platform, shellName, displayServer, nil
}

// Search runs a query and returns ranked, placeholder-filled commands.
func (a *App) Search(ctx context.Context, opts SearchOptions) ([]search.Result, error) {
	limit, err := a.resolveLimit(opts.Limit)
	if err != nil {
		return nil, err
	}
	platform, shellName, displayServer, err := a.resolveFilters(opts)
	if err != nil {
		return nil, err
	}

	var warnings []string
	var m *model.Model
	if !opts.Lexical {
		loaded, err := a.EnsureModel(ctx, false)
		if err == nil {
			m = loaded
		} else {
			warnings = append(warnings, "model unavailable: "+err.Error())
		}
	}

	referenceIndex, err := a.EnsureIndex(ctx, m, false, "", "")
	if err != nil {
		return nil, fmt.Errorf("reference index unavailable: %w", err)
	}
	if !indexMatchesModel(referenceIndex, m) {
		// Use the lexical half rather than mixing vectors from another model.
		m = nil
	}

	extraEntries, err := a.userEntries()
	if err != nil {
		return nil, err
	}
	if len(extraEntries) > 0 {
		var embedder index.Embedder
		if m != nil {
			embedder = m
		}
		referenceIndex, err = index.Extend(referenceIndex, extraEntries, embedder)
		if err != nil {
			return nil, fmt.Errorf("user recipes unavailable: %w", err)
		}
	}

	for _, warning := range warnings {
		if _, err := fmt.Fprintln(a.Err, "how:", warning); err != nil {
			return nil, err
		}
	}

	engine := search.New(referenceIndex, m, platform, shellName).
		WithDisplayServer(displayServer).
		WithInstalled(a.installedCommands())
	results, diagnostics := engine.SearchWithDiagnostics(opts.Query, limit)
	if len(results) == 0 {
		return nil, &NoMatchError{
			Platform:      platform,
			Shell:         shellName,
			DisplayServer: displayServer,
			Diagnostics:   diagnostics,
		}
	}
	for i := range results {
		command := fill.FillForShell(results[i].Entry.Command, opts.Query, shellName)
		if generated, ok := compose.Command(opts.Query, index.Entry{Command: command}); ok {
			command = generated
			results[i].Generated = true
		}
		if generated, ok := compose.Options(ctx, a.Paths, referenceIndex.Docs, opts.Query, command); ok {
			command = generated
			results[i].Generated = true
		}
		results[i].Command = command
		results[i].Entry.Command = command
	}
	return results, nil
}

// Random returns up to opts.Limit randomly chosen commands that match the
// active platform, shell, and display environment. It never loads the model:
// sampling the reference table does not use embeddings.
func (a *App) Random(ctx context.Context, opts SearchOptions) ([]search.Result, error) {
	limit, err := a.resolveLimit(opts.Limit)
	if err != nil {
		return nil, err
	}
	platform, shellName, displayServer, err := a.resolveFilters(opts)
	if err != nil {
		return nil, err
	}
	referenceIndex, err := a.EnsureIndex(ctx, nil, false, "", "")
	if err != nil {
		return nil, fmt.Errorf("reference index unavailable: %w", err)
	}
	extraEntries, err := a.userEntries()
	if err != nil {
		return nil, err
	}
	if len(extraEntries) > 0 {
		referenceIndex, err = index.Extend(referenceIndex, extraEntries, nil)
		if err != nil {
			return nil, fmt.Errorf("user recipes unavailable: %w", err)
		}
	}
	results := search.Random(referenceIndex, platform, shellName, displayServer, limit)
	if len(results) == 0 {
		return nil, errors.New("no matching command")
	}
	return results, nil
}

// BrowseOptions selects the slice of the reference table that an interactive
// browser shows.
type BrowseOptions struct {
	Platform      string
	Shell         string
	DisplayServer string
	// All keeps entries whose leading command is not installed on PATH.
	All bool
}

// BrowseResult is the filtered reference table plus the environment that was
// used, so the browser can label its filters.
type BrowseResult struct {
	Entries       []index.Entry
	Platform      string
	Shell         string
	DisplayServer string
}

// Browse returns the compatible installed-command reference table by default,
// including user and project recipes, without loading the embedding model.
// All disables the installed-command filter. It is a read-only listing: unlike
// Search it does not fill placeholders or compose commands.
func (a *App) Browse(ctx context.Context, opts BrowseOptions) (BrowseResult, error) {
	platform, shellName, displayServer, err := a.resolveFilters(SearchOptions{
		Platform:      opts.Platform,
		Shell:         opts.Shell,
		DisplayServer: opts.DisplayServer,
	})
	if err != nil {
		return BrowseResult{}, err
	}
	referenceIndex, err := a.EnsureIndex(ctx, nil, false, "", "")
	if err != nil {
		return BrowseResult{}, fmt.Errorf("reference index unavailable: %w", err)
	}
	extraEntries, err := a.userEntries()
	if err != nil {
		return BrowseResult{}, err
	}
	if len(extraEntries) > 0 {
		referenceIndex, err = index.Extend(referenceIndex, extraEntries, nil)
		if err != nil {
			return BrowseResult{}, fmt.Errorf("user recipes unavailable: %w", err)
		}
	}
	entries := search.Entries(referenceIndex, platform, shellName, displayServer)
	if !opts.All {
		entries = command.FilterAvailable(entries, a.installedCommands())
	}
	return BrowseResult{
		Entries:       entries,
		Platform:      platform,
		Shell:         shellName,
		DisplayServer: displayServer,
	}, nil
}

func (a *App) installedCommands() command.Set {
	if a.InstalledCommands != nil {
		return *a.InstalledCommands
	}
	installed := command.Scan()
	a.InstalledCommands = &installed
	return installed
}

// userEntries loads the user-wide recipe file and the nearest project recipe
// file. Project entries are added last so they win when both files define the
// same command.
func (a *App) userEntries() ([]index.Entry, error) {
	var entries []index.Entry

	userPath := a.Paths.UserRecipesFile()
	if fileExists(userPath) {
		loaded, err := recipes.LoadUserFile(userPath)
		if err != nil {
			return nil, fmt.Errorf("user recipes unavailable: %w", err)
		}
		for i := range loaded {
			loaded[i].Source = "user recipe " + userPath
		}
		entries = append(entries, loaded...)
	}

	workDir := a.WorkDir
	if workDir == "" {
		if dir, err := os.Getwd(); err == nil {
			workDir = dir
		}
	}
	if workDir == "" {
		return entries, nil
	}
	projectPath, err := recipes.FindProjectFile(workDir)
	if err != nil {
		return nil, fmt.Errorf("project recipes unavailable: %w", err)
	}
	if projectPath == "" {
		return entries, nil
	}
	loaded, err := recipes.LoadUserFile(projectPath)
	if err != nil {
		return nil, fmt.Errorf("project recipes unavailable: %w", err)
	}
	for i := range loaded {
		loaded[i].Project = true
		loaded[i].Source = "project recipe " + projectPath
	}
	return append(entries, loaded...), nil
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
	modelStatus := localModelStatus(modelDir)
	indexStatus, idx := localIndexStatus(indexFile)
	recipeEntries, recipeErr := recipes.Load()

	var b []byte
	add := func(format string, args ...any) {
		b = append(b, []byte(fmt.Sprintf(format, args...))...)
	}
	add("how %s\n", a.Version)
	add("os/arch:       %s/%s\n", runtime.GOOS, runtime.GOARCH)
	add("config:        %s\n", a.Paths.ConfigFile())
	add("data:          %s\n", a.Paths.DataDir())
	add("cache:         %s\n", a.Paths.CacheDir())
	add("model:         %s (%s)\n", a.Config.Model, modelStatus)
	add("model dir:     %s\n", modelDir)
	add("index:         %s\n", indexStatus)
	add("index file:    %s\n", indexFile)
	if idx != nil {
		add("index entries: %d\n", idx.Count())
		add("index docs:    %d commands\n", len(idx.Docs))
		add("index source:  %s\n", idx.Source)
		add("index built:   %s\n", idx.BuiltAt.UTC().Format(time.RFC3339))
	}
	add("tldr snapshot:  %s\n", manifest.TldrSnapshot.Revision)
	add("cheat snapshot: %s\n", manifest.CheatSnapshot.Revision)
	if recipeErr != nil {
		add("recipes:       error (%v)\n", recipeErr)
	} else {
		add("recipes:       %d\n", len(recipeEntries))
	}
	if userPath := a.Paths.UserRecipesFile(); fileExists(userPath) {
		if entries, err := recipes.LoadUserFile(userPath); err != nil {
			add("user recipes:   error (%v)\n", err)
		} else {
			add("user recipes:   %d (%s)\n", len(entries), userPath)
		}
	}
	workDir := a.WorkDir
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	if workDir != "" {
		if path, err := recipes.FindProjectFile(workDir); err != nil {
			add("project recipe: error (%v)\n", err)
		} else if path != "" {
			if entries, err := recipes.LoadUserFile(path); err != nil {
				add("project recipe: error (%v)\n", err)
			} else {
				add("project recipe: %d (%s)\n", len(entries), path)
			}
		}
	}
	add("platform:      %s\n", config.ResolvePlatform(a.Config.Platform))
	add("display:       %s\n", display.Detect())
	return string(b)
}

func localModelStatus(dir string) string {
	missing := missingFiles(dir, "model.safetensors", "tokenizer.json", "config.json")
	if len(missing) > 0 {
		return fmt.Sprintf("not cached (missing %s)", strings.Join(missing, ", "))
	}
	if _, err := model.LoadDir(dir); err != nil {
		return fmt.Sprintf("invalid (%v)", err)
	}
	return "cached (valid)"
}

func localIndexStatus(path string) (string, *index.Index) {
	if !fileExists(path) {
		return "not cached (missing)", nil
	}
	idx, err := index.LoadMetadata(path)
	if err != nil {
		return fmt.Sprintf("invalid (%v)", err), nil
	}
	return "cached (valid)", idx
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func missingFiles(dir string, names ...string) []string {
	var missing []string
	for _, name := range names {
		if !fileExists(filepath.Join(dir, name)) {
			missing = append(missing, name)
		}
	}
	return missing
}
