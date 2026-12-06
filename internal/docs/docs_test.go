package docs

import (
	"context"
	"errors"
	"os/exec"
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
