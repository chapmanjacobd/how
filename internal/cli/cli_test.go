package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chapmanjacobd/how/internal/config"
	"github.com/chapmanjacobd/how/internal/explain"
	"github.com/chapmanjacobd/how/internal/gallery"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/manifest"
	"github.com/chapmanjacobd/how/internal/recipes"
	"github.com/chapmanjacobd/how/internal/search"
	"github.com/chapmanjacobd/how/internal/xdg"
)

func testCLI(t *testing.T) (*CLI, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("HOW_PLATFORM", "linux")
	// Composition consults locally installed man pages, so hide them: their
	// options differ across operating systems and would change query output.
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	paths := xdg.Paths{
		ConfigHome: filepath.Join(dir, "config"),
		DataHome:   filepath.Join(dir, "data"),
		CacheHome:  filepath.Join(dir, "cache"),
	}
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	idx, err := index.Build(entries, testEmbedder{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.Save(paths.IndexFile(manifest.IndexName(config.Default().Model))); err != nil {
		t.Fatal(err)
	}
	c := &CLI{
		Version: "test",
		Stdout:  stdout,
		Stderr:  stderr,
		Stdin:   strings.NewReader(""),
		Paths:   paths,
	}
	return c, stdout, stderr
}

func TestQueryLexical(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "-n", "1", "follow", "a", "log", "file"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "tail -f {{path}}" {
		t.Errorf("stdout = %q, want tail command", got)
	}
}

func TestQueryPrintsDescriptionToStderr(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "-n", "1", "follow", "a", "log", "file"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "tail -f {{path}}" {
		t.Errorf("stdout = %q, want only the command", got)
	}
	if got := stderr.String(); !strings.Contains(got, "# tail — Follow a log file") {
		t.Errorf("stderr = %q, want the prefixed description", got)
	}
}

func TestRedWriterPaintsStderrRed(t *testing.T) {
	var stderr bytes.Buffer
	w := redWriter{w: &stderr}
	if _, err := w.Write([]byte("this is stderr\n")); err != nil {
		t.Fatal(err)
	}
	if got, want := stderr.String(), "\x1b[31mthis is stderr\n\x1b[0m"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

type partialWriter struct {
	bytes.Buffer
	limit int
}

func (w *partialWriter) Write(p []byte) (int, error) {
	n := w.limit
	if n > len(p) {
		n = len(p)
	}
	_, _ = w.Buffer.Write(p[:n])
	return n, nil
}

func TestRedWriterReturnsUnderlyingShortWrite(t *testing.T) {
	stderr := &partialWriter{limit: len(ansiRed) + 1}
	n, err := (redWriter{w: stderr}).Write([]byte("this is stderr\n"))
	if n != 1 {
		t.Errorf("Write() count = %d, want input count 1", n)
	}
	if err != io.ErrShortWrite {
		t.Errorf("Write() error = %v, want %v", err, io.ErrShortWrite)
	}
	if got, want := stderr.String(), ansiRed+"t"; got != want {
		t.Errorf("underlying output = %q, want %q", got, want)
	}
}

func TestNewLeavesNonTerminalStderrPlain(t *testing.T) {
	var stderr bytes.Buffer
	c := New("test", &bytes.Buffer{}, &stderr, strings.NewReader(""))
	c.println(c.Stderr, "this is stderr")
	if got, want := stderr.String(), "this is stderr\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

func TestQueryNoDescription(t *testing.T) {
	c, _, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "--no-description", "follow", "a", "log", "file"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := stderr.String(); got != "" {
		t.Errorf("stderr = %q, want no descriptions", got)
	}
}

func TestQueryTable(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "--table", "follow", "a", "log", "file"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	out := stdout.String()
	if !strings.Contains(out, "DESCRIPTION") || !strings.Contains(out, "COMMAND") {
		t.Errorf("table output is missing headers:\n%s", out)
	}
	if !strings.Contains(out, "Follow a log file") || !strings.Contains(out, "tail -f {{path}}") {
		t.Errorf("table output is missing the description or command:\n%s", out)
	}
	if got := stderr.String(); got != "" {
		t.Errorf("stderr = %q, want no descriptions in table mode", got)
	}
}

func TestQueryTableUsesComposedCommand(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{
		"--lexical", "--table", "list", "containers", "with", "labels",
	})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	out := stdout.String()
	if !strings.Contains(out, `docker ps --format '{{.Names}}\t{{.Labels}}'`) {
		t.Errorf("table output = %q, want the composed command", out)
	}
	if strings.Contains(out, "docker ps --format '{{.Names}}'") {
		t.Errorf("table output = %q, want no uncomposed template", out)
	}
}

func TestResultsExposeRenderedCommandAndLowConfidence(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := &CLI{Stdout: &stdout, Stderr: &stderr}
	result := search.Result{
		Entry:      index.Entry{Description: "description", Command: "tool {{path}}"},
		Command:    "tool actual.txt",
		Confidence: search.ConfidenceLow,
	}
	if code := c.printResults(context.Background(), []search.Result{result}, resultOutput{asTable: true}); code != 0 {
		t.Fatalf("printResults(table) code = %d", code)
	}
	if !strings.Contains(stdout.String(), "tool actual.txt") ||
		strings.Contains(stdout.String(), "{{path}}") {
		t.Errorf("table output = %q, want rendered command", stdout.String())
	}
	if strings.Contains(stderr.String(), "low-confidence match") {
		t.Errorf("table stderr = %q, want no low-confidence warning without verbose", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := c.printResults(context.Background(), []search.Result{result}, resultOutput{}); code != 0 {
		t.Fatalf("printResults(human) code = %d", code)
	}
	if strings.Contains(stderr.String(), "low-confidence match") {
		t.Errorf("human stderr = %q, want no low-confidence warning without verbose", stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != "tool actual.txt" {
		t.Errorf("human command = %q, want rendered command", got)
	}

	stdout.Reset()
	stderr.Reset()
	if code := c.printResults(context.Background(), []search.Result{result}, resultOutput{verbose: true}); code != 0 {
		t.Fatalf("printResults(verbose) code = %d", code)
	}
	if !strings.Contains(stderr.String(), "low-confidence match") {
		t.Errorf("verbose stderr = %q, want low-confidence warning", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := c.printResults(context.Background(), []search.Result{result}, resultOutput{asJSON: true}); code != 0 {
		t.Fatalf("printResults(json) code = %d", code)
	}
	var got []jsonResult
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(got) != 1 || got[0].Command != "tool actual.txt" ||
		got[0].Confidence != search.ConfidenceLow {
		t.Errorf("JSON result = %+v, want rendered command and low confidence", got)
	}
	if stderr.Len() != 0 {
		t.Errorf("JSON stderr = %q, want machine-readable output only", stderr.String())
	}
}

func TestQueryReportsNoMatchRecovery(t *testing.T) {
	c, _, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "tell", "me", "a", "joke"})
	if code != 1 {
		t.Fatalf("Run() code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "no relevant command found") ||
		!strings.Contains(stderr.String(), "shorter description") {
		t.Errorf("stderr = %q, want actionable no-match guidance", stderr)
	}
}

func TestQuerySupportsDoubleDashForLeadingHyphen(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{
		"--lexical", "-n", "1", "--", "--follow", "a", "log", "file",
	})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "tail -f {{path}}" {
		t.Errorf("stdout = %q, want the query after -- to be searched", got)
	}
}

func TestExplainNamesEvidenceAndActiveFilters(t *testing.T) {
	c, _, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{
		"--lexical", "--explain", "--platform", "linux", "--shell", "bash",
		"--display-server", "x11", "follow", "a", "log", "file",
	})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	out := stderr.String()
	for _, want := range []string{
		"active filters: platform=linux, shell=bash, display-server=x11",
		"rank score",
		"semantic evidence",
		"lexical evidence",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stderr = %q, want %q", out, want)
		}
	}
}

func writeFishCompletion(t *testing.T, c *CLI, command, body string) {
	t.Helper()
	dir := filepath.Join(c.Paths.DataHome, "fish", "vendor_completions.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, command+".fish")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExplainCommandFlagsOnePerLine(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "less", `complete -c less -s F -l quit-if-one-screen -d 'quit if one screen'
complete -c less -s S -l chop-long-lines -d 'chop long lines'
complete -c less -s R -l RAW-CONTROL-CHARS -d 'raw control characters'
complete -c less -s X -l no-init -d 'no terminal initialization'
`)
	if code := c.Run(context.Background(), []string{"explain", "less", "-FSRX"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	want := "-F, --quit-if-one-screen: quit if one screen\n" +
		"-S, --chop-long-lines: chop long lines\n" +
		"-R, --RAW-CONTROL-CHARS: raw control characters\n" +
		"-X, --no-init: no terminal initialization\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want no diagnostics", stderr.String())
	}
}

func TestExplainWithoutFlagsListsAllDocumentedFlags(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "less", `complete -c less -s F -l quit-if-one-screen -d 'quit if one screen'
complete -c less -s S -l chop-long-lines -d 'chop long lines'
`)
	if code := c.Run(context.Background(), []string{"explain", "less"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	want := "-F, --quit-if-one-screen: quit if one screen\n" +
		"-S, --chop-long-lines: chop long lines\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestExplainHelpAndMissingDocumentation(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"explain", "--help"}); code != 0 {
		t.Fatalf("explain --help code = %d, stderr = %s", code, stderr)
	}
	if got := stdout.String(); !strings.Contains(got, "Usage:") || !strings.Contains(got, "how explain [--brief] [--json] <command>") {
		t.Errorf("explain --help output = %q, want explain usage", got)
	}

	stdout.Reset()
	stderr.Reset()
	if code := c.Run(context.Background(), []string{"explain", "no-such-command", "-x"}); code != 1 {
		t.Errorf("explain missing command code = %d, want 1", code)
	}
	if got := stderr.String(); !strings.Contains(got, "no local documentation found") {
		t.Errorf("stderr = %q, want missing documentation error", got)
	}
}

func TestExplainArgumentDetails(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "tool", `complete -c tool -s c -l color -d 'Colorize output' -r -a 'always auto never'
complete -c tool -s o -l output -d 'Write output' -r -a '(__fish_complete_path)'
`)
	if code := c.Run(context.Background(), []string{"explain", "tool", "--color=always", "--output=file"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	want := "-c, --color=VALUE: Colorize output (choices: always, auto, never)\n" +
		"-o, --output=<path>: Write output (accepts: path)\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestExplainBrief(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "tool", `complete -c tool -s f -l force -d 'Force the operation. Use with care.'
`)
	if code := c.Run(context.Background(), []string{"explain", "--brief", "tool", "-f"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got, want := stdout.String(), "-f, --force: Force the operation.\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestExplainJSON(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "tool", `complete -c tool -s c -l color -d 'Colorize output. Use when needed.' -r -a 'always auto never'
`)
	if code := c.Run(context.Background(), []string{"explain", "--brief", "--json", "tool", "--color"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var got []explain.CommandExplanation
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	want := []explain.CommandExplanation{{
		Command: "tool",
		Flags: []explain.Flag{{
			Name:        "-c, --color",
			Description: "Colorize output.",
			Documented:  true,
			TakesValue:  true,
			Values:      []string{"always", "auto", "never"},
		}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON = %+v, want %+v", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want no diagnostics", stderr.String())
	}
}

func TestExplainPipeline(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "curl", `complete -c curl -s f -l fail -d 'Fail fast'
complete -c curl -s s -l silent -d 'Silent mode'
complete -c curl -s S -l show-error -d 'Show errors'
complete -c curl -s L -l location -d 'Follow redirects'
`)
	writeFishCompletion(t, c, "jq", `complete -c jq -s r -l raw-output -d 'Output raw strings'
`)
	line := "curl -fsSL https://example.com | jq -r .name"
	if code := c.Run(context.Background(), []string{"explain", line}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	want := "curl:\n" +
		"  -f, --fail: Fail fast\n" +
		"  -s, --silent: Silent mode\n" +
		"  -S, --show-error: Show errors\n" +
		"  -L, --location: Follow redirects\n" +
		"\n" +
		"jq:\n" +
		"  -r, --raw-output: Output raw strings\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}

	stdout.Reset()
	stderr.Reset()
	if code := c.Run(context.Background(), []string{"explain", "--json", line}); code != 0 {
		t.Fatalf("Run(json) code = %d, stderr = %s", code, stderr)
	}
	var gotJSON []explain.CommandExplanation
	if err := json.Unmarshal(stdout.Bytes(), &gotJSON); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(gotJSON) != 2 || gotJSON[0].Command != "curl" || gotJSON[1].Command != "jq" {
		t.Errorf("pipeline JSON = %+v, want curl and jq groups", gotJSON)
	}
	if len(gotJSON[0].Flags) != 4 || gotJSON[1].Flags[0].Name != "-r, --raw-output" {
		t.Errorf("pipeline JSON flags = %+v, want explained flags for both commands", gotJSON)
	}
}

func TestQueryExplainFlags(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "tail", `complete -c tail -s f -l follow -d 'Follow the file'
`)
	if code := c.Run(context.Background(), []string{
		"--lexical", "-n", "1", "--explain", "follow", "a", "log", "file",
	}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "tail -f {{path}}" {
		t.Errorf("stdout = %q, want tail command", got)
	}
	if got := stderr.String(); !strings.Contains(got, "# -f, --follow: Follow the file\n") {
		t.Errorf("stderr = %q, want flag explanation", got)
	}
}

func TestQueryExplainFlagsJSON(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	writeFishCompletion(t, c, "tail", `complete -c tail -s f -l follow -d 'Follow the file'
`)
	if code := c.Run(context.Background(), []string{
		"--lexical", "-n", "1", "--json", "--explain", "follow", "a", "log", "file",
	}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var results []jsonResult
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(results) != 1 || len(results[0].FlagExplanations) != 1 {
		t.Fatalf("JSON results = %+v, want one result with one explanation group", results)
	}
	flags := results[0].FlagExplanations[0].Flags
	if len(flags) != 1 || flags[0].Name != "-f, --follow" || flags[0].Description != "Follow the file" {
		t.Errorf("flag explanations = %+v, want -f, --follow", flags)
	}
}

func TestQueryRejectsConflictingOutputModes(t *testing.T) {
	c, _, _ := testCLI(t)
	if code := c.Run(context.Background(), []string{"--json", "--table", "list", "files"}); code != 2 {
		t.Errorf("Run() code = %d, want 2", code)
	}
}

func TestRandom(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"random"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got == "" {
		t.Error("stdout is empty, want a random command")
	}
	if got := stderr.String(); !strings.Contains(got, "# ") {
		t.Errorf("stderr = %q, want a prefixed description", got)
	}
}

func TestRandomJSON(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"random", "-n", "5", "--json"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var results []jsonResult
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(results) == 0 || len(results) > 5 {
		t.Fatalf("len(results) = %d, want between 1 and 5", len(results))
	}
	if results[0].Command == "" {
		t.Error("random result has an empty command")
	}
}

func TestGalleryHelp(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"gallery", "--help"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := stdout.String(); !strings.Contains(got, "read-only") {
		t.Errorf("stdout = %q, want gallery help", got)
	}
	if got := stdout.String(); !strings.Contains(got, "--all") {
		t.Errorf("stdout = %q, want the --all gallery option", got)
	}
}

func TestGalleryNeedsTerminal(t *testing.T) {
	c, _, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"gallery"}); code != 2 {
		t.Errorf("Run() code = %d, want 2", code)
	}
	if got := stderr.String(); !strings.Contains(got, "interactive terminal") {
		t.Errorf("stderr = %q, want an interactive-terminal hint", got)
	}
}

func TestGalleryPrintsSelection(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	var query string
	c.GalleryRun = func(_ context.Context, model *gallery.Model, _ io.Reader, _ io.Writer) (gallery.Selection, error) {
		query = model.Query()
		entry, ok := model.Selected()
		if !ok {
			t.Fatal("gallery model has no selection")
		}
		return gallery.Selection{Entry: entry, OK: true}, nil
	}
	code := c.Run(context.Background(), []string{"gallery", "--all", "--query", "list files"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if query != "list files" {
		t.Errorf("gallery query = %q, want %q", query, "list files")
	}
	if got := strings.TrimSpace(stdout.String()); got == "" {
		t.Error("stdout is empty, want the selected command")
	}
	if got := stderr.String(); !strings.Contains(got, "# ") {
		t.Errorf("stderr = %q, want a prefixed description", got)
	}
}

func TestGalleryQuitPrintsNothing(t *testing.T) {
	c, stdout, _ := testCLI(t)
	c.GalleryRun = func(_ context.Context, _ *gallery.Model, _ io.Reader, _ io.Writer) (gallery.Selection, error) {
		return gallery.Selection{}, nil
	}
	if code := c.Run(context.Background(), []string{"gallery"}); code != 0 {
		t.Errorf("Run() code = %d, want 0", code)
	}
	if got := stdout.String(); got != "" {
		t.Errorf("stdout = %q, want nothing after quitting", got)
	}
}

func TestQueryFromStdin(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	c.Stdin = strings.NewReader("list open ports\n")
	if code := c.Run(context.Background(), []string{"--lexical"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got == "" || strings.Contains(got, "Usage:") {
		t.Errorf("stdout = %q, want a command from the stdin query", got)
	}
}

func TestQueryJSON(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "--json", "-n", "1", "rename", "all", "jpg", "files", "to", "png"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var results []jsonResult
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if results[0].Command != `for f in *.jpg; do mv -- "$f" "${f%.*}.png"; done` {
		t.Errorf("command = %q", results[0].Command)
	}
	if !results[0].Recipe {
		t.Errorf("recipe = false, want true")
	}
}

func TestQueryComposesDockerColumns(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "--json", "-n", "1", "list", "containers", "with", "labels"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var results []jsonResult
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if !results[0].Generated {
		t.Errorf("generated = false, want true")
	}
	if results[0].Command != `docker ps --format '{{.Names}}\t{{.Labels}}'` {
		t.Errorf("command = %q", results[0].Command)
	}
}

func TestQueryShellFiltering(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	t.Setenv("SHELL", "/usr/bin/fish")
	code := c.Run(context.Background(), []string{"--lexical", "-n", "1", "rename", "all", "jpg", "files", "to", "png"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	want := "for f in *.jpg; mv -- $f (string replace -r '\\.jpg$' '.png' $f); end"
	if got := strings.TrimSpace(stdout.String()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}

	stdout.Reset()
	code = c.Run(context.Background(), []string{"--lexical", "-n", "1", "--shell", "bash", "rename", "all", "jpg", "files", "to", "png"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	want = `for f in *.jpg; do mv -- "$f" "${f%.*}.png"; done`
	if got := strings.TrimSpace(stdout.String()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestQueryDisplayServerFiltering(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	// Pass the display environment explicitly: auto detection follows
	// runtime.GOOS, so it differs between CI runners. Detect has its own tests.
	code := c.Run(context.Background(), []string{"--lexical", "-n", "1", "--display-server", "wayland", "record", "the", "screen"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "wf-recorder -f {{destination}}" {
		t.Errorf("stdout = %q, want the Wayland recorder", got)
	}

	stdout.Reset()
	code = c.Run(context.Background(), []string{"--lexical", "-n", "1", "--display-server", "x11", "record", "the", "screen"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); !strings.Contains(got, "ffmpeg -f x11grab") {
		t.Errorf("stdout = %q, want the X11 recorder", got)
	}

	stdout.Reset()
	code = c.Run(context.Background(), []string{"--lexical", "-n", "1", "--platform", "windows", "--shell", "cmd", "--display-server", "windows", "copy", "to", "the", "clipboard"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "clip < {{path}}" {
		t.Errorf("stdout = %q, want the Windows clipboard command", got)
	}

	stdout.Reset()
	code = c.Run(context.Background(), []string{"--lexical", "-n", "1", "--platform", "osx", "--shell", "zsh", "--display-server", "macos", "copy", "to", "the", "clipboard"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "pbcopy < {{path}}" {
		t.Errorf("stdout = %q, want the macOS clipboard command", got)
	}
}

func TestQueryWindowsShell(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	code := c.Run(context.Background(), []string{"--lexical", "-n", "1", "--shell", "powershell", "list", "files", "in", "a", "directory"})
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Get-ChildItem {{path}}" {
		t.Errorf("stdout = %q, want the PowerShell command", got)
	}
}

func TestInit(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"init", "zsh"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "bindkey '^G' _how_widget") {
		t.Errorf("zsh output does not contain binding:\n%s", stdout)
	}
}

func TestInitPick(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"init", "zsh", "--pick"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "fzf") || !strings.Contains(stdout.String(), "how -n 5") {
		t.Errorf("zsh --pick output does not use fzf:\n%s", stdout)
	}
}

func TestCompletions(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"completions", "bash"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "complete -F _how_completions how") {
		t.Errorf("bash completion output =\n%s", stdout)
	}
}

func TestCompletionQueryIsNotReserved(t *testing.T) {
	c, stdout, _ := testCLI(t)
	c.Run(context.Background(), []string{"completion", "for", "bash"})
	if strings.Contains(stdout.String(), "complete -F _how_completions") {
		t.Errorf("query was treated as a completion request:\n%s", stdout)
	}
}

func TestInitPowerShell(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"init", "powershell"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "Set-PSReadLineKeyHandler -Chord 'Ctrl+g'") {
		t.Errorf("powershell output does not contain binding:\n%s", stdout)
	}
}

func TestDoctorBeforeFirstRun(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"doctor"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	out := stdout.String()
	if !strings.Contains(out, "not cached") {
		t.Errorf("doctor output does not report cache status:\n%s", out)
	}
	if !strings.Contains(out, "data:") || !strings.Contains(out, "config:") {
		t.Errorf("doctor output is missing paths:\n%s", out)
	}
}

func TestModelList(t *testing.T) {
	c, stdout, stderr := testCLI(t)
	if code := c.Run(context.Background(), []string{"model", "--list"}); code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "blink-8M") {
		t.Errorf("model --list output = %q", stdout)
	}
}

func TestEmptyQuery(t *testing.T) {
	c, _, _ := testCLI(t)
	if code := c.Run(context.Background(), []string{}); code != 1 {
		t.Errorf("Run() code = %d, want 1", code)
	}
}

func TestQueryRejectsOutOfRangeResultCount(t *testing.T) {
	tests := [][]string{
		{"-n", "-1", "list", "files"},
		{"-n", "1001", "list", "files"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			c, _, _ := testCLI(t)
			if code := c.Run(context.Background(), args); code != 2 {
				t.Errorf("Run(%v) code = %d, want 2", args, code)
			}
		})
	}
}

func TestReservedWordsDoNotShadowQueries(t *testing.T) {
	t.Setenv("HOW_MODEL", "custom")
	tests := []struct {
		name    string
		args    []string
		notWant string
	}{
		{"help", []string{"help", "me", "find", "large", "files"}, "Usage:"},
		{"init", []string{"init", "a", "git", "repo"}, "how init:"},
		{"model", []string{"model", "a", "database"}, "rows x"},
		{"index", []string{"index", "a", "directory"}, "commands indexed"},
		{"doctor", []string{"doctor", "my", "system"}, "os/arch:"},
		{"gallery", []string{"gallery", "docker", "images"}, "read-only command browser"},
		{"explain", []string{"explain", "list", "files", "in", "a", "directory"}, "how explain -"},
		{"version", []string{"version", "control", "changes"}, "how v"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, stdout, _ := testCLI(t)
			c.Run(context.Background(), tt.args)
			if got := stdout.String(); strings.Contains(got, tt.notWant) {
				t.Errorf("Run(%v) output = %q, want a query rather than subcommand output containing %q",
					tt.args, got, tt.notWant)
			}
		})
	}
}

func TestInvocationClassifiers(t *testing.T) {
	initTests := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"zsh"}, true},
		{[]string{"zsh", "--pick"}, true},
		{[]string{"--pick"}, true},
		{[]string{"sh"}, true},
		{[]string{"auto"}, true},
		{[]string{"powershell"}, true},
		{[]string{"ps1"}, true},
		{[]string{"cmd"}, true},
		{[]string{"--unknown"}, false},
		{[]string{"a", "git", "repo"}, false},
		{[]string{"zsh", "bash"}, false},
		{[]string{"nushell"}, false},
	}
	for _, tt := range initTests {
		if got := isInitInvocation(tt.args); got != tt.want {
			t.Errorf("isInitInvocation(%v) = %v, want %v", tt.args, got, tt.want)
		}
	}

	explainTests := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"--help"}, true},
		{[]string{"less"}, true},
		{[]string{"less", "-FSRX"}, true},
		{[]string{"git", "log", "--graph"}, true},
		{[]string{"list", "files", "in", "a", "directory"}, false},
		{[]string{"how", "to", "list", "files"}, false},
	}
	for _, tt := range explainTests {
		if got := isExplainInvocation(tt.args); got != tt.want {
			t.Errorf("isExplainInvocation(%v) = %v, want %v", tt.args, got, tt.want)
		}
	}

	flagTests := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"--list"}, true},
		{[]string{"--tldr", "dir"}, true},
		{[]string{"a", "database"}, false},
	}

	completionTests := []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"bash"}, true},
		{[]string{"powershell"}, true},
		{[]string{"for", "bash"}, false},
		{[]string{"unknown"}, false},
	}
	for _, tt := range completionTests {
		if got := isCompletionInvocation(tt.args); got != tt.want {
			t.Errorf("isCompletionInvocation(%v) = %v, want %v", tt.args, got, tt.want)
		}
	}
	for _, tt := range flagTests {
		if got := isFlagInvocation(tt.args); got != tt.want {
			t.Errorf("isFlagInvocation(%v) = %v, want %v", tt.args, got, tt.want)
		}
	}
}

func TestDocsProgressReportsBarAndSummary(t *testing.T) {
	c := &CLI{}
	var out bytes.Buffer
	progress := c.docsProgress(&out)
	progress.Begin(true)
	progress.Update(1, 2, "git-log")
	progress.Finish(2)
	got := out.String()
	if !strings.Contains(got, "first run") || !strings.Contains(got, "reading local man pages and completions") {
		t.Errorf("docsProgress output = %q, want a one-time first-run explanation", got)
	}
	if !strings.Contains(got, "reading local docs") {
		t.Errorf("docsProgress output = %q, want a progress line", got)
	}
	if !strings.Contains(got, "git-log") {
		t.Errorf("docsProgress output = %q, want the page being read", got)
	}
	if !strings.Contains(got, "captured options for 2 commands") {
		t.Errorf("docsProgress output = %q, want a summary", got)
	}
}

func TestDocsProgressAnnouncesOnlyFirstRun(t *testing.T) {
	tests := []struct {
		name     string
		firstRun bool
		want     string
	}{
		{"first run", true, "first run"},
		{"rebuild", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &CLI{}
			var out bytes.Buffer
			progress := c.docsProgress(&out)
			progress.Begin(tt.firstRun)
			got := out.String()
			if tt.want == "" {
				if got != "" {
					t.Errorf("docsProgress Begin(false) = %q, want no output", got)
				}
				return
			}
			if !strings.Contains(got, tt.want) {
				t.Errorf("docsProgress Begin(true) = %q, want the first-run explanation", got)
			}
		})
	}
}

func TestDocsProgressRendersVisibleTrack(t *testing.T) {
	tests := []struct {
		name  string
		done  int
		total int
		want  string
	}{
		{"quarter", 1, 4, "[======>-----------------] 25%"},
		{"complete", 4, 4, "[========================] 100%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &CLI{}
			var out bytes.Buffer
			progress := c.docsProgress(&out)
			progress.Update(tt.done, tt.total, "git")
			if got := out.String(); !strings.Contains(got, tt.want) {
				t.Errorf("docsProgress Update(%d, %d) = %q, want %q", tt.done, tt.total, got, tt.want)
			}
		})
	}
}

func TestDocsProgressShowsPageBeingRead(t *testing.T) {
	c := &CLI{}
	var out bytes.Buffer
	progress := c.docsProgress(&out)
	progress.Update(1, 4, "git-log")
	progress.Update(2, 4, "zsh")
	got := out.String()
	if !strings.Contains(got, "git-log") || !strings.Contains(got, "zsh") {
		t.Errorf("docsProgress output = %q, want both pages", got)
	}
}

func TestDocsProgressShowsPageWhenScanStarts(t *testing.T) {
	c := &CLI{}
	var out bytes.Buffer
	current := time.Unix(0, 0)
	progress := c.docsProgressWith(&out, func() time.Time { return current })
	progress.Update(1, 4, "git-log")
	out.Reset()
	current = current.Add(docsProgressNameInterval)
	progress.Update(1, 4, "zsh")
	if got := out.String(); !strings.Contains(got, "zsh") {
		t.Errorf("docsProgress output = %q, want the page that started scanning", got)
	}
}

func TestDocsProgressThrottlesRapidPageChanges(t *testing.T) {
	c := &CLI{}
	var out bytes.Buffer
	current := time.Unix(0, 0)
	progress := c.docsProgressWith(&out, func() time.Time { return current })
	progress.Update(1, 4, "git")
	out.Reset()
	progress.Update(1, 4, "git-log")
	if got := out.String(); got != "" {
		t.Errorf("docsProgress output = %q, want no write inside the throttle window", got)
	}
	current = current.Add(docsProgressNameInterval)
	progress.Update(1, 4, "zsh")
	if got := out.String(); !strings.Contains(got, "zsh") {
		t.Errorf("docsProgress output = %q, want the page after the throttle window", got)
	}
}

func TestDocsProgressTruncatesLongPageName(t *testing.T) {
	c := &CLI{}
	var out bytes.Buffer
	progress := c.docsProgress(&out)
	long := strings.Repeat("a", docsProgressNameWidth+20)
	progress.Update(1, 2, long)
	got := out.String()
	if strings.Contains(got, long) {
		t.Errorf("docsProgress output = %q, want the page name truncated", got)
	}
	if !strings.Contains(got, strings.Repeat("a", docsProgressNameWidth-3)+"...") {
		t.Errorf("docsProgress output = %q, want a truncated page name", got)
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
