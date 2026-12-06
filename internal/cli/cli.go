// Package cli implements how's command-line interface.
package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"golang.org/x/term"

	"github.com/xk/how/internal/app"
	"github.com/xk/how/internal/config"
	"github.com/xk/how/internal/fetch"
	"github.com/xk/how/internal/manifest"
	"github.com/xk/how/internal/search"
	"github.com/xk/how/internal/shell"
	"github.com/xk/how/internal/xdg"
)

// CLI holds the streams and environment for one invocation.
type CLI struct {
	Version string
	Stdout  io.Writer
	Stderr  io.Writer
	Stdin   io.Reader
	Paths   xdg.Paths
}

// New returns a CLI using the process streams.
func New(version string, stdout, stderr io.Writer, stdin io.Reader) *CLI {
	return &CLI{Version: version, Stdout: stdout, Stderr: stderr, Stdin: stdin, Paths: xdg.FromEnv()}
}

// Run executes args and returns a process exit code.
func (c *CLI) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		c.usage(c.Stderr)
		return 1
	}

	switch args[0] {
	case "help", "-h", "--help":
		c.usage(c.Stdout)
		return 0
	case "version", "--version":
		fmt.Fprintf(c.Stdout, "how %s\n", versionOrDev(c.Version))
		return 0
	case "init":
		return c.runInit(args[1:])
	case "doctor":
		return c.runDoctor(ctx, args[1:])
	case "model":
		return c.runModel(ctx, args[1:])
	case "index":
		return c.runIndex(ctx, args[1:])
	default:
		return c.runQuery(ctx, args)
	}
}

func (c *CLI) runInit(args []string) int {
	if len(args) > 1 {
		fmt.Fprintln(c.Stderr, "how init: expected at most one shell name")
		return 2
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	script, err := shell.Script(name)
	if err != nil {
		fmt.Fprintln(c.Stderr, "how init:", err)
		return 2
	}
	fmt.Fprint(c.Stdout, script)
	return 0
}

func (c *CLI) runDoctor(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	a, _, err := c.setup()
	if err != nil {
		fmt.Fprintln(c.Stderr, "how:", err)
		return 1
	}
	fmt.Fprint(c.Stdout, a.Doctor())
	return 0
}

func (c *CLI) runModel(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("model", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	var force, list bool
	fs.BoolVar(&force, "force", false, "download again even if the model is cached")
	fs.BoolVar(&list, "list", false, "list built-in models")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if list {
		names := make([]string, 0, len(manifest.Models))
		for name := range manifest.Models {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			model := manifest.Models[name]
			fmt.Fprintf(c.Stdout, "%-24s %s\n", name, model.Description)
		}
		return 0
	}

	a, _, err := c.setup()
	if err != nil {
		fmt.Fprintln(c.Stderr, "how:", err)
		return 1
	}
	m, err := a.EnsureModel(ctx, true, force)
	if err != nil {
		fmt.Fprintln(c.Stderr, "how model:", err)
		return 1
	}
	fmt.Fprintf(c.Stdout, "%s\n", a.ModelDir())
	fmt.Fprintf(c.Stdout, "%d rows x %d dimensions\n", m.Rows(), m.Dim())
	return 0
}

func (c *CLI) runIndex(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	var rebuild bool
	var tldrDir, cheatDir string
	fs.BoolVar(&rebuild, "rebuild", false, "rebuild even if an index is cached")
	fs.StringVar(&tldrDir, "tldr", "", "build from a local tldr repository instead of downloading")
	fs.StringVar(&cheatDir, "cheat", "", "build from a local cheat/cheatsheets repository instead of downloading")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	a, _, err := c.setup()
	if err != nil {
		fmt.Fprintln(c.Stderr, "how:", err)
		return 1
	}

	var idxPath string
	var count int
	if rebuild || tldrDir != "" || cheatDir != "" {
		idxPath, count, err = a.BuildIndex(ctx, tldrDir, cheatDir)
	} else {
		m, modelErr := a.EnsureModel(ctx, true, false)
		if modelErr != nil {
			fmt.Fprintln(c.Stderr, "how index:", modelErr)
			return 1
		}
		idx, indexErr := a.EnsureIndex(ctx, m, true, false, "", "")
		if indexErr != nil {
			fmt.Fprintln(c.Stderr, "how index:", indexErr)
			return 1
		}
		idxPath, count = a.IndexFile(), idx.Count()
	}
	if err != nil {
		fmt.Fprintln(c.Stderr, "how index:", err)
		return 1
	}
	fmt.Fprintf(c.Stdout, "%s\n%d commands indexed\n", idxPath, count)
	return 0
}

func (c *CLI) runQuery(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("how", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	fs.Usage = func() { c.usage(c.Stderr) }

	var results int
	var asJSON, explain, lexical, offline, verbose bool
	var platform string
	fs.IntVar(&results, "n", 0, "number of commands to print")
	fs.IntVar(&results, "results", 0, "number of commands to print")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.BoolVar(&explain, "explain", false, "show the matched page and score")
	fs.BoolVar(&lexical, "lexical", false, "use BM25 only, without the embedding model")
	fs.BoolVar(&offline, "offline", false, "do not use the network")
	fs.BoolVar(&verbose, "verbose", false, "print cache and fallback details")
	fs.StringVar(&platform, "platform", "", "tldr platform: auto, common, linux, osx, windows")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	query := strings.Join(fs.Args(), " ")
	if query == "" {
		if c.stdinIsTerminal() {
			c.usage(c.Stderr)
			return 1
		}
		data, err := io.ReadAll(c.Stdin)
		if err != nil {
			fmt.Fprintln(c.Stderr, "how:", err)
			return 1
		}
		query = strings.TrimSpace(string(data))
	}
	if query == "" {
		c.usage(c.Stderr)
		return 1
	}

	a, cfg, err := c.setup()
	if err != nil {
		fmt.Fprintln(c.Stderr, "how:", err)
		return 1
	}
	limit := cfg.Results
	if results > 0 {
		limit = results
	}

	res, err := a.Search(ctx, app.SearchOptions{
		Query:    query,
		Limit:    limit,
		Lexical:  lexical,
		Offline:  offline,
		Platform: platform,
		Verbose:  verbose,
	})
	if err != nil {
		fmt.Fprintln(c.Stderr, "how:", err)
		return 1
	}

	if asJSON {
		return c.printJSON(res)
	}
	for _, result := range res {
		fmt.Fprintln(c.Stdout, result.Entry.Command)
		if explain {
			fmt.Fprintf(c.Stderr, "# %s — %s\n", result.Entry.Title, result.Entry.Description)
			if result.Entry.Source != "" {
				fmt.Fprintf(c.Stderr, "# %s\n", result.Entry.Source)
			}
			if result.Generated {
				fmt.Fprintln(c.Stderr, "# composed from the matched table entry")
			}
			fmt.Fprintf(c.Stderr, "# score %.2f (semantic %.2f, lexical %.2f)\n",
				result.Score, result.Semantic, result.Lexical)
		}
	}
	return 0
}

type jsonResult struct {
	Command     string  `json:"command"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Platform    string  `json:"platform"`
	Source      string  `json:"source,omitempty"`
	Recipe      bool    `json:"recipe"`
	Generated   bool    `json:"generated"`
	Score       float64 `json:"score"`
	Semantic    float64 `json:"semantic"`
	Lexical     float64 `json:"lexical"`
}

func (c *CLI) printJSON(results []search.Result) int {
	out := make([]jsonResult, len(results))
	for i, result := range results {
		out[i] = jsonResult{
			Command:     result.Entry.Command,
			Title:       result.Entry.Title,
			Description: result.Entry.Description,
			Platform:    result.Entry.Platform,
			Source:      result.Entry.Source,
			Recipe:      result.Recipe,
			Generated:   result.Generated,
			Score:       result.Score,
			Semantic:    result.Semantic,
			Lexical:     result.Lexical,
		}
	}
	enc := json.NewEncoder(c.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(c.Stderr, "how:", err)
		return 1
	}
	return 0
}

func (c *CLI) setup() (*app.App, config.Config, error) {
	paths := c.Paths
	if paths.ConfigHome == "" {
		paths = xdg.FromEnv()
	}
	cfg, err := config.Load(paths.ConfigFile())
	if err != nil {
		return nil, cfg, err
	}
	if err := config.ApplyEnv(&cfg); err != nil {
		return nil, cfg, err
	}
	a := &app.App{
		Paths:   paths,
		Config:  cfg,
		Out:     c.Stdout,
		Err:     c.Stderr,
		Version: c.Version,
	}
	if c.stderrIsTerminal() {
		a.Progress = newProgress(c.Stderr)
	}
	return a, cfg, nil
}

func (c *CLI) stdinIsTerminal() bool {
	f, ok := c.Stdin.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (c *CLI) stderrIsTerminal() bool {
	f, ok := c.Stderr.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func newProgress(w io.Writer) fetch.Progress {
	last := make(map[string]int64)
	return func(name string, done, total int64) {
		if total <= 0 {
			return
		}
		pct := done * 100 / total
		if pct == last[name] && done != total {
			return
		}
		last[name] = pct
		if done == total {
			fmt.Fprintf(w, "\rhow: downloaded %s (%d%%)\n", name, pct)
			return
		}
		fmt.Fprintf(w, "\rhow: downloading %s... %d%%", name, pct)
	}
}

func (c *CLI) usage(w io.Writer) {
	fmt.Fprint(w, `how - offline shell command helper

Usage:
  how <description>                    print the best matching command
  how -n 3 <description>               print several candidates
  how --json <description>             print JSON
  how --explain <description>          show the matched page and score
  how --lexical <description>          use BM25 only, without the model
  how --offline <description>          do not use the network
  how init [zsh|bash|fish]             print shell integration
  how model [--force] [--list]         download or inspect the embedding model
  how index [--rebuild] [--tldr DIR] [--cheat DIR]
                                       build the command reference table
  how doctor                           show cache paths and status
  how version                          print the version

The first query downloads the embedding model plus the tldr and
cheat/cheatsheets snapshots into $XDG_DATA_HOME/how (usually
~/.local/share/how). After that, queries work offline. Set HOW_OFFLINE=true
to refuse network access.

Configuration: $XDG_CONFIG_HOME/how/config.toml
`)
}

func versionOrDev(version string) string {
	if version == "" {
		return "dev"
	}
	return version
}
