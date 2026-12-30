// Package cli implements how's command-line interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/chapmanjacobd/how/internal/app"
	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/docs"
	"github.com/chapmanjacobd/how/internal/explain"
	"github.com/chapmanjacobd/how/internal/fetch"
	"github.com/chapmanjacobd/how/internal/gallery"
	"github.com/chapmanjacobd/how/internal/search"
	"github.com/chapmanjacobd/how/internal/shell"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// CLI holds the streams and environment for one invocation.
type CLI struct {
	Version string
	Stdout  io.Writer
	Stderr  io.Writer
	Stdin   io.Reader
	Paths   xdg.Paths

	// GalleryRun overrides the interactive gallery driver in tests. A nil
	// value uses gallery.Run.
	GalleryRun func(context.Context, *gallery.Model, io.Reader, io.Writer) (gallery.Selection, error)

	writeErr error
}

// New returns a CLI using the process streams.
func New(version string, stdout, stderr io.Writer, stdin io.Reader) *CLI {
	return &CLI{Version: version, Stdout: stdout, Stderr: colorStderr(stderr), Stdin: stdin, Paths: xdg.FromEnv()}
}

const (
	ansiRed   = "\x1b[31m"
	ansiReset = "\x1b[0m"
)

// redWriter paints everything sent to stderr red. The terminal is responsible
// for showing which lines came from stderr, so this mirrors libstderred for Go
// programs, whose raw writes libstderred cannot intercept.
type redWriter struct {
	w io.Writer
}

func (w redWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	out := make([]byte, 0, len(ansiRed)+len(p)+len(ansiReset))
	out = append(out, ansiRed...)
	out = append(out, p...)
	out = append(out, ansiReset...)
	n, err := w.w.Write(out)
	written := n - len(ansiRed)
	if written < 0 {
		written = 0
	}
	if written > len(p) {
		written = len(p)
	}
	if err != nil {
		return written, err
	}
	if n != len(out) {
		return written, io.ErrShortWrite
	}
	return len(p), nil
}

// colorStderr wraps a terminal stderr in red unless the user asked for plain
// output. Pipes and files stay byte-for-byte raw.
func colorStderr(w io.Writer) io.Writer {
	f, ok := w.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return w
	}
	if os.Getenv("NO_COLOR") != "" {
		return w
	}
	return redWriter{w: w}
}

// Run executes args and returns a process exit code.
func (c *CLI) Run(ctx context.Context, args []string) int {
	code := c.run(ctx, args)
	if code == 0 && c.writeErr != nil {
		return 1
	}
	return code
}

func (c *CLI) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		c.usage(c.Stderr)
		return 1
	}

	switch args[0] {
	case "-h", "--help":
		c.usage(c.Stdout)
		return 0
	case "help":
		if len(args) == 1 {
			c.usage(c.Stdout)
			return 0
		}
	case "--version":
		c.print(c.Stdout, "how %s\n", versionOrDev(c.Version))
		return 0
	case "version":
		if len(args) == 1 {
			c.print(c.Stdout, "how %s\n", versionOrDev(c.Version))
			return 0
		}
	case "init":
		if isInitInvocation(args[1:]) {
			return c.runInit(args[1:])
		}
	case "completion", "completions":
		if isCompletionInvocation(args[1:]) {
			return c.runCompletion(args[1:])
		}
	case "doctor":
		if len(args) == 1 {
			return c.runDoctor(ctx, args[1:])
		}
	case "random":
		if isFlagInvocation(args[1:]) {
			return c.runRandom(ctx, args[1:])
		}
	case "gallery":
		if isFlagInvocation(args[1:]) {
			return c.runGallery(ctx, args[1:])
		}
	case "explain":
		if isExplainInvocation(args[1:]) {
			return c.runExplain(ctx, args[1:])
		}
	case "model":
		if isFlagInvocation(args[1:]) {
			return c.runModel(ctx, args[1:])
		}
	case "index":
		if isFlagInvocation(args[1:]) {
			return c.runIndex(ctx, args[1:])
		}
	}
	return c.runQuery(ctx, args)
}

// isInitInvocation reports whether init's arguments unambiguously ask for a
// shell integration script. Anything else is a natural-language query.
func isInitInvocation(args []string) bool {
	name := ""
	for _, arg := range args {
		switch {
		case arg == "--pick" || arg == "--fzf":
			continue
		case strings.HasPrefix(arg, "-"):
			return false
		case name != "":
			return false
		default:
			name = arg
		}
	}
	switch strings.ToLower(name) {
	case "", "auto", "sh", "zsh", "bash", "fish", "powershell", "pwsh", "ps1", "cmd":
		return true
	default:
		return false
	}
}

// isFlagInvocation reports whether args look like subcommand flags rather than
// words from a natural-language request. Commands such as "how model a
// database" are queries, while "how model --list" is the model command.
// isCompletionInvocation reports whether completions' arguments name a shell.
// "how completions for bash" is a query, not a completion request.
func isCompletionInvocation(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if len(args) > 1 {
		return false
	}
	switch strings.ToLower(args[0]) {
	case "", "auto", "sh", "zsh", "bash", "fish", "powershell", "pwsh", "ps1", "cmd":
		return true
	default:
		return false
	}
}

func isFlagInvocation(args []string) bool {
	return len(args) == 0 || strings.HasPrefix(args[0], "-")
}

// isExplainInvocation reports whether explain's arguments name a command to
// document instead of a natural-language query. A bare command or any flag
// after the command selects explain; "how explain how to list files" remains
// a query.
func isExplainInvocation(args []string) bool {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return true
	}
	if len(args) == 1 {
		return true
	}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "-") {
			return true
		}
	}
	return false
}

func (c *CLI) runInit(args []string) int {
	name := ""
	pick := false
	for _, arg := range args {
		switch {
		case arg == "--pick" || arg == "--fzf":
			pick = true
		case strings.HasPrefix(arg, "-"):
			c.println(c.Stderr, "how init: unknown flag", arg)
			return 2
		case name != "":
			c.println(c.Stderr, "how init: expected at most one shell name")
			return 2
		default:
			name = arg
		}
	}
	script, err := shell.ScriptWithOptions(name, shell.Options{Pick: pick})
	if err != nil {
		c.println(c.Stderr, "how init:", err)
		return 2
	}
	c.print(c.Stdout, "%s", script)
	return 0
}

func (c *CLI) runCompletion(args []string) int {
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	script, err := shell.Completion(name)
	if err != nil {
		c.println(c.Stderr, "how completions:", err)
		return 2
	}
	c.print(c.Stdout, "%s", script)
	return 0
}

func (c *CLI) runDoctor(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		c.println(c.Stderr, "how doctor: unexpected arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	a, err := c.setup()
	if err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	c.print(c.Stdout, "%s", a.Doctor())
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
	if fs.NArg() > 0 {
		c.println(c.Stderr, "how model: unexpected arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	if list {
		for _, info := range app.ModelCatalog() {
			c.print(c.Stdout, "%-24s %s\n", info.Name, info.Description)
		}
		return 0
	}

	a, err := c.setup()
	if err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	status, err := a.EnsureModelStatus(ctx, force)
	if err != nil {
		c.println(c.Stderr, "how model:", err)
		return 1
	}
	c.print(c.Stdout, "%s\n", status.Dir)
	c.print(c.Stdout, "%d rows x %d dimensions\n", status.Rows, status.Dim)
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
	if fs.NArg() > 0 {
		c.println(c.Stderr, "how index: unexpected arguments:", strings.Join(fs.Args(), " "))
		return 2
	}

	a, err := c.setup()
	if err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	res, err := a.Index(ctx, app.IndexOptions{Rebuild: rebuild, TLDRDir: tldrDir, CheatDir: cheatDir})
	if err != nil {
		c.println(c.Stderr, "how index:", err)
		return 1
	}
	c.print(c.Stdout, "%s\n%d commands indexed\n", res.Path, res.Count)
	return 0
}

func (c *CLI) runRandom(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("random", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	fs.Usage = func() { c.usage(c.Stderr) }

	var results int
	var asJSON, asTable, explainFlags, noDescription, verbose bool
	var platform, shellName, displayServer string
	fs.IntVar(&results, "n", 0, "number of commands to print")
	fs.IntVar(&results, "results", 0, "number of commands to print")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.BoolVar(&asTable, "table", false, "print a table with description and command")
	fs.BoolVar(&explainFlags, "explain", false, "show explanations for flags in matched commands")
	fs.BoolVar(&noDescription, "no-description", false, "do not print descriptions to stderr")
	fs.BoolVar(&verbose, "v", false, "show detailed match diagnostics")
	fs.BoolVar(&verbose, "verbose", false, "show detailed match diagnostics")
	fs.StringVar(&platform, "platform", "", "tldr platform: auto, common, linux, osx, windows, android, freebsd, netbsd, openbsd, sunos")
	fs.StringVar(&shellName, "shell", "", "shell family: auto, common, posix, bash, zsh, fish, nushell, elvish, xonsh, murex, powershell, cmd")
	fs.StringVar(&displayServer, "display-server", "", "display environment: auto, common, x11, wayland, windows, macos")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		c.println(c.Stderr, "how random: unexpected arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	if results < 0 || results > config.MaxResults {
		c.println(c.Stderr, "how random: -n must be between 0 and", config.MaxResults)
		return 2
	}
	if asJSON && asTable {
		c.println(c.Stderr, "how random: --json and --table cannot be combined")
		return 2
	}

	a, err := c.setup()
	if err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	res, err := a.Random(ctx, app.SearchOptions{
		Limit:         results,
		Platform:      platform,
		Shell:         shellName,
		DisplayServer: displayServer,
	})
	if err != nil {
		c.println(c.Stderr, "how random:", err)
		return 1
	}
	return c.printResults(ctx, res, resultOutput{
		asJSON:       asJSON,
		asTable:      asTable,
		explainFlags: explainFlags,
		verbose:      verbose,
		describe:     !noDescription,
	})
}

func (c *CLI) runGallery(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("gallery", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	fs.Usage = func() { c.galleryUsage(c.Stderr) }

	var query, platform, shellName, displayServer string
	var noColor, help, all bool
	fs.BoolVar(&help, "h", false, "show gallery help")
	fs.BoolVar(&help, "help", false, "show gallery help")
	fs.BoolVar(&all, "all", false, "show commands whose program is not installed")
	fs.StringVar(&query, "query", "", "initial search filter")
	fs.BoolVar(&noColor, "no-color", false, "disable color")
	fs.StringVar(&platform, "platform", "", "tldr platform: auto, common, linux, osx, windows, android, freebsd, netbsd, openbsd, sunos")
	fs.StringVar(&shellName, "shell", "", "shell family: auto, common, posix, bash, zsh, fish, nushell, elvish, xonsh, murex, powershell, cmd")
	fs.StringVar(&displayServer, "display-server", "", "display environment: auto, common, x11, wayland, windows, macos")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if help {
		c.galleryUsage(c.Stdout)
		return 0
	}
	if fs.NArg() > 0 {
		c.println(c.Stderr, "how gallery: unexpected arguments:", strings.Join(fs.Args(), " "))
		return 2
	}
	if c.GalleryRun == nil && !(c.stdinIsTerminal() && c.stdoutIsTerminal()) {
		c.println(c.Stderr, "how gallery: needs an interactive terminal; try `how random --table` for a pipe")
		return 2
	}

	a, err := c.setup()
	if err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	browse, err := a.Browse(ctx, app.BrowseOptions{
		Platform:      platform,
		Shell:         shellName,
		DisplayServer: displayServer,
		All:           all,
	})
	if err != nil {
		c.println(c.Stderr, "how gallery:", err)
		return 1
	}
	if len(browse.Entries) == 0 {
		if all {
			c.println(c.Stderr, "how gallery: no compatible commands; try relaxing --platform, --shell, or --display-server")
		} else {
			c.println(c.Stderr, "how gallery: no installed commands; try --all or relax --platform, --shell, or --display-server")
		}
		return 1
	}

	model := gallery.New(browse.Entries, gallery.Options{
		Width:  80,
		Height: 24,
		Color:  !noColor && os.Getenv("NO_COLOR") == "" && c.stdoutIsTerminal(),
		Query:  query,
	})
	run := c.GalleryRun
	if run == nil {
		run = gallery.Run
	}
	selection, err := run(ctx, model, c.Stdin, c.Stdout)
	if err != nil && !errors.Is(err, context.Canceled) {
		c.println(c.Stderr, "how gallery:", err)
		return 1
	}
	if !selection.OK {
		return 0
	}
	c.print(c.Stderr, "# %s — %s\n", selection.Entry.Title, selection.Entry.Description)
	c.println(c.Stdout, selection.Entry.Command)
	return 0
}

func (c *CLI) galleryUsage(w io.Writer) {
	c.print(w, "%s", `how gallery - browse the command reference table in a terminal

Usage:
  how gallery [--all] [--query TEXT] [--platform NAME] [--shell NAME]
              [--display-server NAME] [--no-color]

The gallery is read-only: it never runs a command. Enter prints the selected
command after leaving the browser, c copies it with OSC 52, and q quits.
By default, entries whose program is not installed on PATH are hidden; use
--all to show the complete reference table.

Keys:
  ↑/↓, j/k         move            PgUp/PgDn       page
  ←/→              scroll command  r                random selection
  g/G, Home/End    first/last      /                search
  Tab, f/F         next/prev library facet
  c                copy command    Enter            print command
  q, Ctrl+C        quit            Esc              clear filter
`)
}

func (c *CLI) runExplain(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	fs.Usage = func() { c.explainUsage(c.Stderr) }
	var brief, asJSON, help bool
	fs.BoolVar(&brief, "brief", false, "show only the first sentence of each explanation")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.BoolVar(&help, "h", false, "show explain help")
	fs.BoolVar(&help, "help", false, "show explain help")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if help {
		c.explainUsage(c.Stdout)
		return 0
	}
	if fs.NArg() == 0 {
		c.explainUsage(c.Stderr)
		return 1
	}

	commands, err := explain.ParseInvocation(fs.Args())
	if err != nil {
		c.println(c.Stderr, "how explain:", err)
		c.explainUsage(c.Stderr)
		return 2
	}
	explanations := make([]explain.CommandExplanation, 0, len(commands))
	missing := false
	for _, command := range commands {
		doc, err := docs.Lookup(ctx, c.Paths, command.Base, command.Sub)
		if err != nil {
			if errors.Is(err, docs.ErrNotFound) {
				c.print(c.Stderr, "how explain: no local documentation found for %s\n", command.Name())
				if len(commands) == 1 {
					return 1
				}
				missing = true
				continue
			}
			c.println(c.Stderr, "how explain:", err)
			return 1
		}
		explanations = append(explanations, explain.CommandExplanation{
			Command: command.Name(),
			Flags:   explain.Resolve(command, doc.Options),
		})
	}

	if asJSON {
		encoded := explanations
		if brief {
			encoded = briefExplanations(explanations)
		}
		enc := json.NewEncoder(c.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(encoded); err != nil {
			c.println(c.Stderr, "how explain:", err)
			return 1
		}
	} else {
		multiple := len(explanations) > 1
		for i, group := range explanations {
			if multiple {
				if i > 0 {
					c.println(c.Stdout)
				}
				c.println(c.Stdout, group.Command+":")
			}
			prefix := ""
			if multiple {
				prefix = "  "
			}
			for _, flag := range group.Flags {
				c.print(c.Stdout, "%s%s\n", prefix, flag.Line(brief))
			}
		}
	}
	if missing {
		return 1
	}
	return 0
}

func briefExplanations(explanations []explain.CommandExplanation) []explain.CommandExplanation {
	out := make([]explain.CommandExplanation, len(explanations))
	for i, explanation := range explanations {
		flags := make([]explain.Flag, len(explanation.Flags))
		copy(flags, explanation.Flags)
		for j := range flags {
			flags[j].Description = explain.FirstSentence(flags[j].Description)
		}
		out[i] = explain.CommandExplanation{Command: explanation.Command, Flags: flags}
	}
	return out
}

func (c *CLI) generatedFlagExplanations(ctx context.Context, commandLine string) ([]explain.CommandExplanation, []string) {
	commands, err := explain.ParseCommandLine(commandLine)
	if err != nil {
		cmd, parseErr := explain.ParseCommand(strings.Fields(commandLine))
		if parseErr != nil {
			return nil, nil
		}
		commands = []explain.Command{cmd}
	}
	var out []explain.CommandExplanation
	var missing []string
	for _, command := range commands {
		doc, err := docs.Lookup(ctx, c.Paths, command.Base, command.Sub)
		if err != nil {
			missing = append(missing, command.Name())
			continue
		}
		flags := explain.ResolvePresent(command, doc.Options)
		if len(flags) == 0 {
			continue
		}
		out = append(out, explain.CommandExplanation{Command: command.Name(), Flags: flags})
	}
	return out, missing
}

func (c *CLI) printGeneratedFlagExplanations(ctx context.Context, result search.Result) {
	groups, missing := c.generatedFlagExplanations(ctx, renderedCommand(result))
	multiple := len(groups) > 1
	for _, group := range groups {
		if multiple {
			c.print(c.Stderr, "# %s:\n", group.Command)
		}
		for _, flag := range group.Flags {
			c.print(c.Stderr, "# %s\n", flag.Line(false))
		}
	}
	for _, name := range missing {
		c.print(c.Stderr, "# no local documentation found for %s\n", name)
	}
}

func (c *CLI) explainUsage(w io.Writer) {
	c.print(w, "%s", `how explain - explain command-line flags from local documentation

Usage:
  how explain [--brief] [--json] <command> [flags...]
  how explain [--brief] [--json] '<command> ... | <command> ...'

Prints one line per requested flag with documented argument placeholders,
choices, and value kinds, using local man pages or shell completion files.
With no flags, lists every documented flag for the command.

Options:
  --brief   print only the first sentence of each explanation
  --json    print machine-readable explanations

Examples:
  how explain less -FSRX
  how explain --brief git log --oneline
  how explain 'curl -fsSL https://example.com | jq -r .name'
`)
}

func (c *CLI) runQuery(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("how", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	fs.Usage = func() { c.usage(c.Stderr) }

	var results int
	var asJSON, asTable, explain, explainFlags, lexical, noDescription, verbose bool
	var platform, shellName, displayServer string
	fs.IntVar(&results, "n", 0, "number of commands to print")
	fs.IntVar(&results, "results", 0, "number of commands to print")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.BoolVar(&asTable, "table", false, "print a table with description and command")
	fs.BoolVar(&explain, "explain", false, "show the matched entry and score")
	fs.BoolVar(&explainFlags, "explain", false, "show explanations for flags in matched commands")
	fs.BoolVar(&lexical, "lexical", false, "rank with BM25 only")
	fs.BoolVar(&noDescription, "no-description", false, "do not print descriptions to stderr")
	fs.BoolVar(&verbose, "v", false, "show detailed match diagnostics")
	fs.BoolVar(&verbose, "verbose", false, "show detailed match diagnostics")
	fs.StringVar(&platform, "platform", "", "tldr platform: auto, common, linux, osx, windows, android, freebsd, netbsd, openbsd, sunos")
	fs.StringVar(&shellName, "shell", "", "shell family: auto, common, posix, bash, zsh, fish, nushell, elvish, xonsh, murex, powershell, cmd")
	fs.StringVar(&displayServer, "display-server", "", "display environment: auto, common, x11, wayland, windows, macos")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if results < 0 || results > config.MaxResults {
		c.println(c.Stderr, "how: -n must be between 0 and", config.MaxResults)
		return 2
	}
	if asJSON && asTable {
		c.println(c.Stderr, "how: --json and --table cannot be combined")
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
			c.println(c.Stderr, "how:", err)
			return 1
		}
		query = strings.TrimSpace(string(data))
	}
	if query == "" {
		c.usage(c.Stderr)
		return 1
	}

	a, err := c.setup()
	if err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	res, err := a.Search(ctx, app.SearchOptions{
		Query:         query,
		Limit:         results,
		Lexical:       lexical,
		Platform:      platform,
		Shell:         shellName,
		DisplayServer: displayServer,
	})
	if err != nil {
		var noMatch *app.NoMatchError
		if errors.As(err, &noMatch) {
			c.println(c.Stderr, "how:", err)
			c.println(c.Stderr, "how:", noMatch.Guidance())
			return 1
		}
		c.println(c.Stderr, "how:", err)
		return 1
	}

	return c.printResults(ctx, res, resultOutput{
		asJSON:       asJSON,
		asTable:      asTable,
		explain:      explain,
		explainFlags: explainFlags,
		verbose:      verbose,
		describe:     !noDescription,
	})
}

// resultOutput controls how search results are rendered.
type resultOutput struct {
	asJSON       bool
	asTable      bool
	explain      bool
	explainFlags bool
	verbose      bool
	describe     bool
}

func (c *CLI) printResults(ctx context.Context, results []search.Result, opts resultOutput) int {
	if opts.asJSON {
		return c.printJSON(ctx, results, opts.explainFlags)
	}
	if opts.verbose && hasLowConfidence(results) {
		c.println(c.Stderr, "# low-confidence match — verify the command or refine the query")
	}
	if opts.asTable {
		c.printTable(results)
		if opts.explainFlags {
			for _, result := range results {
				c.printGeneratedFlagExplanations(ctx, result)
			}
		}
		return 0
	}
	if opts.explain && len(results) > 0 {
		result := results[0]
		c.print(c.Stderr, "# active filters: platform=%s, shell=%s, display-server=%s\n",
			filterValue(result.FilterPlatform),
			filterValue(result.FilterShell),
			filterValue(result.FilterDisplayServer),
		)
	}
	for _, result := range results {
		if opts.describe || opts.explain {
			c.print(c.Stderr, "# %s — %s\n", result.Entry.Title, result.Entry.Description)
		}
		c.println(c.Stdout, renderedCommand(result))
		if opts.explain {
			if result.Entry.Source != "" {
				c.print(c.Stderr, "# %s\n", result.Entry.Source)
			}
			if result.Generated {
				c.println(c.Stderr, "# composed from the matched table entry")
			}
			c.print(c.Stderr, "# confidence %s\n", filterValue(result.Confidence))
			c.print(c.Stderr, "# rank score %.2f (semantic evidence %.2f, lexical evidence %.2f; rank includes boosts)\n",
				result.Score, result.Semantic, result.Lexical)
		}
		if opts.explainFlags {
			c.printGeneratedFlagExplanations(ctx, result)
		}
	}
	return 0
}

func hasLowConfidence(results []search.Result) bool {
	for _, result := range results {
		if result.Confidence == search.ConfidenceLow {
			return true
		}
	}
	return false
}

func (c *CLI) printTable(results []search.Result) {
	var out strings.Builder
	w := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "DESCRIPTION\tCOMMAND"); err != nil {
		c.writeErr = err
		return
	}
	for _, result := range results {
		if _, err := fmt.Fprintf(w, "%s\t%s\n", tableCell(result.Entry.Description), tableCell(renderedCommand(result))); err != nil {
			c.writeErr = err
			return
		}
	}
	if err := w.Flush(); err != nil {
		c.writeErr = err
		return
	}
	c.print(c.Stdout, "%s", out.String())
}

func renderedCommand(result search.Result) string {
	if result.Command != "" {
		return result.Command
	}
	return result.Entry.Command
}

func filterValue(value string) string {
	if value == "" {
		return "unspecified"
	}
	return value
}

var tableCellReplacer = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")

// tableCell keeps one entry on one table row without collapsing meaningful
// spacing inside a command.
func tableCell(value string) string {
	return tableCellReplacer.Replace(value)
}

type jsonResult struct {
	Command          string                       `json:"command"`
	Title            string                       `json:"title"`
	Description      string                       `json:"description"`
	Platform         string                       `json:"platform"`
	Source           string                       `json:"source,omitempty"`
	Recipe           bool                         `json:"recipe"`
	Project          bool                         `json:"project"`
	Generated        bool                         `json:"generated"`
	Confidence       string                       `json:"confidence,omitempty"`
	Score            float64                      `json:"score"`
	Semantic         float64                      `json:"semantic"`
	Lexical          float64                      `json:"lexical"`
	FlagExplanations []explain.CommandExplanation `json:"flag_explanations,omitempty"`
}

func (c *CLI) printJSON(ctx context.Context, results []search.Result, explainFlags bool) int {
	out := make([]jsonResult, len(results))
	for i, result := range results {
		item := jsonResult{
			Command:     renderedCommand(result),
			Title:       result.Entry.Title,
			Description: result.Entry.Description,
			Platform:    result.Entry.Platform,
			Source:      result.Entry.Source,
			Recipe:      result.Recipe,
			Project:     result.Entry.Project,
			Generated:   result.Generated,
			Confidence:  result.Confidence,
			Score:       result.Score,
			Semantic:    result.Semantic,
			Lexical:     result.Lexical,
		}
		if explainFlags {
			groups, _ := c.generatedFlagExplanations(ctx, item.Command)
			item.FlagExplanations = groups
		}
		out[i] = item
	}
	enc := json.NewEncoder(c.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		c.println(c.Stderr, "how:", err)
		return 1
	}
	return 0
}

func (c *CLI) setup() (*app.App, error) {
	opts := app.OpenOptions{
		Paths:   c.Paths,
		Version: versionOrDev(c.Version),
		Err:     c.Stderr,
	}
	if c.stderrIsTerminal() {
		opts.Progress = c.newProgress(c.Stderr)
		opts.DocsProgress = c.docsProgress(c.Stderr)
	}
	return app.Open(opts)
}

func (c *CLI) stdinIsTerminal() bool {
	f, ok := c.Stdin.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (c *CLI) stdoutIsTerminal() bool {
	f, ok := c.Stdout.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (c *CLI) stderrIsTerminal() bool {
	w := c.Stderr
	if red, ok := w.(redWriter); ok {
		w = red.w
	}
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (c *CLI) newProgress(w io.Writer) fetch.Progress {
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
			c.print(w, "\rhow: downloaded %s (%d%%)\n", name, pct)
			return
		}
		c.print(w, "\rhow: downloading %s... %d%%", name, pct)
	}
}

const (
	docsProgressWidth     = 24
	docsProgressNameWidth = 24
	// Longest progress line: prefix, brackets, " 100%", and the padded name.
	docsProgressLineWidth = 24 + 2 + 5 + 1 + docsProgressNameWidth
	// A page name that changes without the percentage moving is limited to
	// this rate. Scanning publishes every page as it starts, but writing the
	// terminal on each one would cost more than it shows.
	docsProgressNameInterval = 50 * time.Millisecond
)

// docsProgress reports local documentation capture without hiding that the
// first index build can take a while. It is used only when stderr is a
// terminal, so scripts keep stderr quiet.
func (c *CLI) docsProgress(w io.Writer) app.DocsProgress {
	return c.docsProgressWith(w, time.Now)
}

func (c *CLI) docsProgressWith(w io.Writer, now func() time.Time) app.DocsProgress {
	lastPct := -1
	lastName := ""
	var lastWrite time.Time
	shown := false
	return app.DocsProgress{
		Begin: func(firstRun bool) {
			if firstRun {
				c.print(w, "how: first run: reading local man pages and completions\n")
			}
		},
		Update: func(done, total int, name string) {
			if total <= 0 {
				return
			}
			pct := done * 100 / total
			if pct == lastPct && name == lastName {
				return
			}
			current := now()
			if pct == lastPct && current.Sub(lastWrite) < docsProgressNameInterval {
				return
			}
			lastPct = pct
			lastName = name
			lastWrite = current
			shown = true
			filled := docsProgressWidth * done / total
			if filled > docsProgressWidth {
				filled = docsProgressWidth
			}
			bar := strings.Repeat("=", filled)
			if filled < docsProgressWidth {
				bar += ">" + strings.Repeat("-", docsProgressWidth-filled-1)
			}
			c.print(w, "\rhow: reading local docs [%s] %d%% %-*s", bar, pct, docsProgressNameWidth, fitDocsProgressName(name))
		},
		Finish: func(captured int) {
			if shown {
				c.print(w, "\r%s\r", strings.Repeat(" ", docsProgressLineWidth))
			}
			switch {
			case captured > 0:
				c.print(w, "how: captured options for %d commands\n", captured)
			case shown:
				c.print(w, "how: no local man pages or completions found\n")
			}
		},
	}
}

// fitDocsProgressName keeps the progress line a fixed width so a shorter name
// never leaves characters from the previous one behind.
func fitDocsProgressName(name string) string {
	if len(name) <= docsProgressNameWidth {
		return name
	}
	return name[:docsProgressNameWidth-3] + "..."
}

func (c *CLI) usage(w io.Writer) {
	c.print(w, "%s", `how - offline shell command helper

Usage:
  how <description>                    print the best matching command
  how -n 3 <description>               print several candidates
  how --json <description>             print JSON
  how --table <description>            print a table with description and command
  how --explain <description>          show the matched entry and score
  how --explain <description>    explain flags in each matched command
  how -v, --verbose <description>      show detailed match diagnostics
  how --lexical <description>          rank with BM25 only
  how --no-description <description>   do not print descriptions to stderr
  how --platform NAME <description>    search a specific tldr platform
  how --shell NAME <description>       search a shell family (auto, common, posix, bash, zsh, fish, nushell, elvish, xonsh, murex, powershell, cmd)
  how --display-server NAME <description>
                                       search a display environment (auto, common, x11, wayland, windows, macos)
  how -- <description beginning with a hyphen>
                                       use -- before a query that starts with -
  how random [-n N] [--table] [--json] [--explain] [--verbose]
                                       print random commands from the index
  how gallery [--all] [--query TEXT] [--platform NAME] [--shell NAME]
              [--display-server NAME] [--no-color]
                                       browse the reference table in a
                                       read-only terminal gallery
  how explain [--brief] [--json] <command> [flags...]
                                       explain each command flag from local docs
  how init [zsh|bash|fish|powershell] [--pick]
                                       print shell integration; --pick uses fzf
  how completions [zsh|bash|fish|powershell]
                                       print shell completion
  how model [--force] [--list]         download or inspect the embedding model
  how index [--rebuild] [--tldr DIR] [--cheat DIR]
                                       build the command index
  how doctor                           show cache paths and status
  how version                          print the version

Each printed command is preceded by its "# title — description" line on
stderr, shown in red on a terminal. Use --no-description to suppress it or
NO_COLOR to keep stderr plain.

how uses the network only when a required file is missing. Models and indexes
live in $XDG_DATA_HOME/how. Snapshots live in $XDG_CACHE_HOME/how.

Configuration: $XDG_CONFIG_HOME/how/config.toml
User recipes:  $XDG_CONFIG_HOME/how/recipes.json
Project recipes: .how-recipes.json, found in the current directory or a parent
`)
}

// print writes formatted output and records the first write error so Run can
// report it as a failed invocation.
func (c *CLI) print(w io.Writer, format string, args ...any) {
	if c.writeErr != nil {
		return
	}
	_, c.writeErr = fmt.Fprintf(w, format, args...)
}

func (c *CLI) println(w io.Writer, args ...any) {
	if c.writeErr != nil {
		return
	}
	_, c.writeErr = fmt.Fprintln(w, args...)
}

func versionOrDev(version string) string {
	if version == "" {
		return "dev"
	}
	return version
}
