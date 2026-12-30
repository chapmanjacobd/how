package docs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/xdg"
)

func TestParseMan(t *testing.T) {
	text := `LS(1)

OPTIONS
     -a, --all
            do not ignore entries starting with .

     -I, --ignore=PATTERN
            do not list implied entries matching shell PATTERN

     -l     use a long listing format

     -n, --last int
            show the last int entries

     --preserve[=ATTR_LIST]
            preserve attributes

     -r, -R, --recursive
            list subdirectories recursively
`
	options := ParseMan(text)
	tests := []struct {
		long        string
		short       string
		takesValue  bool
		description string
	}{
		{"--all", "-a", false, "do not ignore entries starting with ."},
		{"--ignore", "-I", true, "do not list implied entries matching shell PATTERN"},
		{"", "-l", false, "use a long listing format"},
		{"--last", "-n", true, "show the last int entries"},
		{"--preserve", "", false, "preserve attributes"},
		{"--recursive", "-r", false, "list subdirectories recursively"},
	}
	if len(options) != len(tests) {
		t.Fatalf("len(options) = %d, want %d: %+v", len(options), len(tests), options)
	}
	for i, tt := range tests {
		got := options[i]
		if got.Long != tt.long || got.Short != tt.short || got.TakesValue != tt.takesValue {
			t.Errorf("option %d = %+v, want long=%q short=%q takesValue=%v", i, got, tt.long, tt.short, tt.takesValue)
		}
		if got.Description != tt.description {
			t.Errorf("option %d description = %q, want %q", i, got.Description, tt.description)
		}
	}
}

func TestParseManOptionAliasesSeparatedByOr(t *testing.T) {
	text := `LESS(1)

OPTIONS
     -F or --quit-if-one-screen
            Causes less to automatically exit if the entire file can be displayed on the first screen.

     -R or --RAW-CONTROL-CHARS
            Like -r, but only a limited set of escape sequences are output in "raw" form.
`
	options := ParseMan(text)
	if len(options) != 2 {
		t.Fatalf("len(options) = %d, want 2: %+v", len(options), options)
	}
	quit := options[0]
	if quit.Short != "-F" || quit.Long != "--quit-if-one-screen" || quit.TakesValue ||
		quit.Description != "Causes less to automatically exit if the entire file can be displayed on the first screen." {
		t.Errorf("-F option = %+v, want aliases and description", quit)
	}
	raw := options[1]
	if raw.Short != "-R" || raw.Long != "--RAW-CONTROL-CHARS" || raw.TakesValue ||
		raw.Description != `Like -r, but only a limited set of escape sequences are output in "raw" form.` {
		t.Errorf("-R option = %+v, want aliases and description", raw)
	}
}

func TestParseManShortAttachedValue(t *testing.T) {
	text := `FIND(1)

OPTIONS
     -Olevel
            enable optimisation level
`
	options := ParseMan(text)
	if len(options) != 1 {
		t.Fatalf("len(options) = %d, want 1: %+v", len(options), options)
	}
	if options[0].Short != "-O" || !options[0].TakesValue {
		t.Errorf("option = %+v, want -O with TakesValue", options[0])
	}
}

func TestParseManValueMetadata(t *testing.T) {
	text := `LS(1)

OPTIONS
     --sort=WORD
            sort by WORD instead of name: none (-U), size (-S), time (-t), extension (-X), width

     --color[=WHEN]
            colorize the output; WHEN can be 'always', 'auto', or 'never'

     --since=<date>
            show commits more recent than <date>

     -I, --ignore=PATTERN
            do not list implied entries matching shell PATTERN

     -o, --output=FILE
            write output to FILE
`
	options := ParseMan(text)
	byLong := make(map[string]Option)
	for _, option := range options {
		byLong[option.Long] = option
	}

	sort := byLong["--sort"]
	if !sort.TakesValue || sort.ValueName != "WORD" {
		t.Errorf("--sort = %+v, want a WORD value", sort)
	}
	if got, want := sort.Values, []string{"none", "size", "time", "extension", "width"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--sort values = %v, want %v", got, want)
	}

	color := byLong["--color"]
	if color.TakesValue || !color.OptionalValue || color.ValueName != "WHEN" {
		t.Errorf("--color = %+v, want an optional WHEN value", color)
	}
	if got, want := color.Values, []string{"always", "auto", "never"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--color values = %v, want %v", got, want)
	}

	since := byLong["--since"]
	if !since.TakesValue || since.ValueName != "date" {
		t.Errorf("--since = %+v, want a date value", since)
	}

	ignore := byLong["--ignore"]
	if !ignore.TakesValue || ignore.ValueName != "PATTERN" || ignore.ValueKind != "pattern" {
		t.Errorf("--ignore = %+v, want a pattern value", ignore)
	}

	output := byLong["--output"]
	if !output.TakesValue || output.ValueName != "FILE" || output.ValueKind != "file" {
		t.Errorf("--output = %+v, want a file value", output)
	}
}

func TestParseManOptionalBracketValueName(t *testing.T) {
	text := `HEAD(1)

OPTIONS
     -n, --lines=[-]NUM
            print the first NUM lines instead of the first 10
`
	options := ParseMan(text)
	if len(options) != 1 {
		t.Fatalf("len(options) = %d, want 1: %+v", len(options), options)
	}
	got := options[0]
	if !got.OptionalValue || got.TakesValue || got.ValueName != "NUM" {
		t.Errorf("--lines = %+v, want optional NUM value", got)
	}
}

func TestParseManSingleDashLongOptions(t *testing.T) {
	text := `FIND(1)

OPTIONS
     -path pattern
            File name matches shell pattern

     -fprint0
            Print the full file name followed by a null character.
`
	options := ParseMan(text)
	byLong := make(map[string]Option)
	for _, option := range options {
		byLong[option.Long] = option
	}
	path := byLong["-path"]
	if !path.TakesValue || path.ValueName != "pattern" || path.ValueKind != ValueKindPattern {
		t.Errorf("-path = %+v, want a pattern value", path)
	}
	if _, ok := byLong["-fprint0"]; !ok {
		t.Errorf("options = %+v, want -fprint0", options)
	}
}

func TestParseManRejectsProseBeginningWithFlag(t *testing.T) {
	text := `TOOL(1)

OPTIONS
     --summary are supported. Diff stat formats are not implemented.

     -p option produces patch text.
`
	options := ParseMan(text)
	if len(options) != 0 {
		t.Errorf("ParseMan() = %+v, want no options from prose", options)
	}
}

func TestParseManKeepsWrappedLineStartingWithHyphen(t *testing.T) {
	text := `LESS(1)

OPTIONS
     -S or --chop-long-lines
            Causes lines longer than the screen width to be chopped rather than
            wrapped. While the --header option is active, the
            -S option is ignored, and lines longer than the screen width are truncated.

     -X or --no-init
            Disables sending the termcap initialization and deinitialization strings.
`
	options := ParseMan(text)
	if len(options) != 2 {
		t.Fatalf("len(options) = %d, want 2: %+v", len(options), options)
	}
	chop := options[0]
	wantChop := "Causes lines longer than the screen width to be chopped rather than wrapped. " +
		"While the --header option is active, the -S option is ignored, and lines longer than the screen width are truncated."
	if chop.Description != wantChop {
		t.Errorf("-S description = %q, want %q", chop.Description, wantChop)
	}
	if options[1].Long != "--no-init" || options[1].Short != "-X" {
		t.Errorf("-X option = %+v, want parsed after -S description", options[1])
	}
}

func TestParseManJoinsHyphenatedDescription(t *testing.T) {
	text := "TOOL(1)\n\nOPTIONS\n     --style=WORD\n            use style WORD for entries: none, clas\u2010\n            sify, other\n"
	options := ParseMan(text)
	if len(options) != 1 {
		t.Fatalf("len(options) = %d, want 1: %+v", len(options), options)
	}
	if got, want := options[0].Values, []string{"none", "classify", "other"}; !reflect.DeepEqual(got, want) {
		t.Errorf("values = %v, want %v", got, want)
	}
}

func TestParseManShortAttachedValueName(t *testing.T) {
	text := `FIND(1)

OPTIONS
     -Olevel
            enable optimisation level
`
	options := ParseMan(text)
	if len(options) != 1 {
		t.Fatalf("len(options) = %d, want 1: %+v", len(options), options)
	}
	if options[0].Short != "-O" || !options[0].TakesValue || !options[0].Attached || options[0].ValueName != "level" {
		t.Errorf("option = %+v, want attached -O with a level value", options[0])
	}
}

func TestParseFish(t *testing.T) {
	text := `complete -c fd -l and -d 'Additional search patterns' -r
complete -c fd -s d -l max-depth -d 'Set maximum search depth' -r
complete -c fd -s e -l extension -d 'Filter by extension' -r
complete -c fd -l hidden -d 'Search hidden files'
`
	options := ParseFish(text)
	if len(options) != 4 {
		t.Fatalf("len(options) = %d, want 4: %+v", len(options), options)
	}
	byLong := make(map[string]Option)
	for _, option := range options {
		byLong[option.Long] = option
	}
	if got := byLong["--and"]; !got.TakesValue || got.Description != "Additional search patterns" {
		t.Errorf("--and = %+v", got)
	}
	if got := byLong["--max-depth"]; got.Short != "-d" || !got.TakesValue {
		t.Errorf("--max-depth = %+v", got)
	}
	if got := byLong["--hidden"]; got.TakesValue {
		t.Errorf("--hidden takes a value: %+v", got)
	}
}

func TestParseFishValueMetadata(t *testing.T) {
	text := `complete -c bat -l color -d 'Specify when to use colors' -r -a 'always auto never'
complete -c bat -l output -d 'Write to a file' -r -a '(__fish_complete_path)'
complete -c bat -l directory -d 'Choose a directory' -r -a '(__fish_complete_directories)'
complete -c bat -l user -d 'Run as a user' -r -a '(__fish_complete_users)'
`
	options := ParseFish(text)
	byLong := make(map[string]Option)
	for _, option := range options {
		byLong[option.Long] = option
	}

	if got, want := byLong["--color"].Values, []string{"always", "auto", "never"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--color values = %v, want %v", got, want)
	}
	if got := byLong["--output"].ValueKind; got != "path" {
		t.Errorf("--output kind = %q, want path", got)
	}
	if got := byLong["--directory"].ValueKind; got != "directory" {
		t.Errorf("--directory kind = %q, want directory", got)
	}
	if got := byLong["--user"].ValueKind; got != "user" {
		t.Errorf("--user kind = %q, want user", got)
	}
}

func TestParseZshValueMetadata(t *testing.T) {
	options := ParseZsh(`_arguments '--color[colorize]:when:(always auto never)' '--output[write to file]:file:_files' '--directory[target]:dir:_directories' '--user[run as]:user:_users'`)
	byLong := make(map[string]Option)
	for _, option := range options {
		byLong[option.Long] = option
	}
	if got, want := byLong["--color"].Values, []string{"always", "auto", "never"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--color values = %v, want %v", got, want)
	}
	if !byLong["--color"].TakesValue {
		t.Errorf("--color = %+v, want TakesValue", byLong["--color"])
	}
	if got := byLong["--output"].ValueKind; got != "file" {
		t.Errorf("--output kind = %q, want file", got)
	}
	if got := byLong["--directory"].ValueKind; got != "directory" {
		t.Errorf("--directory kind = %q, want directory", got)
	}
	if got := byLong["--user"].ValueKind; got != "user" {
		t.Errorf("--user kind = %q, want user", got)
	}
}

func TestMergeCompletionMetadataEnrichesManOptions(t *testing.T) {
	man := &Docs{
		Name: "tool",
		Options: []Option{
			{Long: "--color"},
			{Long: "--output", TakesValue: true, ValueName: "FILE"},
		},
	}
	completion := &Docs{
		Name:           "tool",
		FromCompletion: true,
		Options: []Option{
			{Long: "--color", TakesValue: true, ValueName: "WHEN", Values: []string{"always", "never"}},
			{Long: "--output", ValueKind: "file"},
			{Long: "--unknown", TakesValue: true},
		},
	}
	mergeCompletionMetadata(man, completion)
	if len(man.Options) != 2 {
		t.Fatalf("merged options = %+v, want only the man page options", man.Options)
	}
	color := man.Options[0]
	if !color.TakesValue || color.ValueName != "WHEN" || !reflect.DeepEqual(color.Values, []string{"always", "never"}) {
		t.Errorf("--color = %+v, want completion metadata", color)
	}
	output := man.Options[1]
	if output.ValueKind != "file" || output.ValueName != "FILE" {
		t.Errorf("--output = %+v, want completion kind and man value name", output)
	}
}

func TestParseZshAndBash(t *testing.T) {
	zsh := ParseZsh(`_arguments '--all[show all]' '-r[reverse]'`)
	if len(zsh) != 2 {
		t.Fatalf("ParseZsh() = %+v", zsh)
	}
	bash := ParseBash(`opts="--all --force -r"`)
	if len(bash) != 3 {
		t.Fatalf("ParseBash() = %+v", bash)
	}
}

func TestParseZshDetectsValueOptions(t *testing.T) {
	options := ParseZsh(`_arguments '--output[write to file]:file:_files' '--all[show all]'`)
	byLong := make(map[string]Option)
	for _, option := range options {
		byLong[option.Long] = option
	}
	if !byLong["--output"].TakesValue {
		t.Errorf("--output = %+v, want TakesValue", byLong["--output"])
	}
	if byLong["--all"].TakesValue {
		t.Errorf("--all = %+v, want no TakesValue", byLong["--all"])
	}
}

func TestParsePowerShellHelp(t *testing.T) {
	text := `NAME
    Get-ChildItem

SYNTAX
    Get-ChildItem [[-Path] <String[]>] [[-Filter] <String>] [-Include <String[]>]
    [-Exclude <String[]>] [-Recurse] [-Force] [-Attributes {Archive | Hidden}]
    [<CommonParameters>]

PARAMETERS
    -Path <String[]>
        Specifies a path to one or more locations.

    -Recurse
        Gets the items in the specified locations and in all child items.

    -Attributes <FileAttributes>
        Specifies the attributes of the items to get.
`
	options := ParsePowerShell(text)
	byName := make(map[string]Option)
	for _, option := range options {
		byName[strings.ToLower(option.Long)] = option
	}
	path := byName["-path"]
	if !path.TakesValue || path.ValueName != "String[]" || path.Description != "Specifies a path to one or more locations." {
		t.Errorf("-Path = %+v, want a typed documented parameter", path)
	}
	recurse := byName["-recurse"]
	if recurse.TakesValue || recurse.Description == "" {
		t.Errorf("-Recurse = %+v, want a switch with a description", recurse)
	}
	attributes := byName["-attributes"]
	if !attributes.TakesValue {
		t.Errorf("-Attributes = %+v, want a value parameter", attributes)
	}
	if got, want := attributes.Values, []string{"Archive", "Hidden"}; !reflect.DeepEqual(got, want) {
		t.Errorf("-Attributes values = %v, want %v", got, want)
	}
}

func TestParseCmdHelp(t *testing.T) {
	text := `Copies one or more files to another location.

COPY [/D] [/V] [/N] [/Y | /-Y] [/Z] [/E:ON | /E:OFF] [/A[[:]attributes]] source [destination]

Options:
  /D           Allow the destination file to be created decrypted.
  /Y           Suppress prompting to confirm creation of a destination file.
  /T:color     Set the console color.
  /?           Display this help message.
  -h, --help   Display this help message.
`
	options := ParseCmd(text)
	byName := make(map[string]Option)
	for _, option := range options {
		byName[strings.ToLower(option.Long)] = option
	}
	for _, name := range []string{"/d", "/v", "/n", "/y", "/-y", "/z", "/a", "/?", "--help"} {
		if _, ok := byName[name]; !ok {
			t.Errorf("ParseCmd() missing %s: %+v", name, options)
		}
	}
	if got := byName["/y"].Description; got != "Suppress prompting to confirm creation of a destination file." {
		t.Errorf("/Y description = %q", got)
	}
	color := byName["/t"]
	if !color.TakesValue || !color.Attached || color.ValueName != "color" {
		t.Errorf("/T = %+v, want an attached value", color)
	}
	attributes := byName["/a"]
	if !attributes.OptionalValue || !attributes.Attached || attributes.ValueName != "attributes" {
		t.Errorf("/A = %+v, want an optional attached value", attributes)
	}
	mode := byName["/e"]
	if !mode.TakesValue || !reflect.DeepEqual(mode.Values, []string{"ON", "OFF"}) {
		t.Errorf("/E = %+v, want ON/OFF choices", mode)
	}
}

func TestLookupWindowsWithFixture(t *testing.T) {
	source := func(_ context.Context, name string, kind windowsHelpKind) (string, error) {
		if name != "Get-ChildItem" {
			return "", ErrNotFound
		}
		switch kind {
		case windowsPowerShellHelp:
			return `SYNTAX
    Get-ChildItem [-Recurse]
PARAMETERS
    -Recurse
        Gets child items.
`, nil
		default:
			return "", ErrNotFound
		}
	}
	doc, err := lookupWindowsWith(context.Background(), []string{"Get-ChildItem"}, source)
	if err != nil {
		t.Fatalf("lookupWindowsWith() error = %v", err)
	}
	if doc.Name != "Get-ChildItem" || len(doc.Options) != 1 || doc.Options[0].Long != "-Recurse" {
		t.Fatalf("lookupWindowsWith() = %+v, want the PowerShell fixture", doc)
	}
}

func TestSafeWindowsHelpNameRejectsShellSyntax(t *testing.T) {
	for _, name := range []string{
		"Get-ChildItem",
		"tool.exe",
	} {
		if !safeWindowsHelpName(name) {
			t.Errorf("safeWindowsHelpName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{
		"tool; Get-Help Secret",
		`tool\..\other`,
		"tool | whoami",
		"tool name",
	} {
		if safeWindowsHelpName(name) {
			t.Errorf("safeWindowsHelpName(%q) = true, want false", name)
		}
	}
}

func TestLookupCompletionsForNamesReadsFishMetadata(t *testing.T) {
	dir := t.TempDir()
	paths := xdg.Paths{DataHome: dir, ConfigHome: filepath.Join(dir, "config")}
	completionDir := filepath.Join(dir, "fish", "vendor_completions.d")
	if err := os.MkdirAll(completionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	completion := "complete -c tool -l color -r -a 'always auto never'\n"
	if err := os.WriteFile(filepath.Join(completionDir, "tool.fish"), []byte(completion), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := lookupCompletionsForNames(context.Background(), paths, []string{"tool"})
	if err != nil {
		t.Fatalf("lookupCompletionsForNames() error = %v", err)
	}
	if !doc.FromCompletion {
		t.Error("doc.FromCompletion = false, want true")
	}
	if len(doc.Options) != 1 || doc.Options[0].Long != "--color" {
		t.Fatalf("options = %+v, want --color", doc.Options)
	}
	if got, want := doc.Options[0].Values, []string{"always", "auto", "never"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--color values = %v, want %v", got, want)
	}
}

func TestLookupRejectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := Lookup(ctx, xdg.FromEnv(), "ls", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Lookup() error = %v, want context.Canceled", err)
	}
}

func TestLookupRealManPage(t *testing.T) {
	if _, err := exec.LookPath("man"); err != nil {
		t.Skip("man is not installed")
	}
	doc, err := Lookup(context.Background(), xdg.FromEnv(), "ls", "")
	if err != nil {
		t.Skipf("man page for ls unavailable: %v", err)
	}
	found := false
	for _, option := range doc.Options {
		// GNU ls documents --all with -a; BSD ls, such as the one on macOS,
		// documents only -a.
		if option.Long == "--all" || option.Short == "-a" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Lookup(ls) did not find --all or -a: %+v", doc.Options[:min(5, len(doc.Options))])
	}
}
