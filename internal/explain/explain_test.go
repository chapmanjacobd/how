package explain

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/chapmanjacobd/how/internal/docs"
)

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want Command
	}{
		{
			name: "command with combined flags",
			args: []string{"less", "-FSRX"},
			want: Command{Base: "less", Args: []string{"-FSRX"}},
		},
		{
			name: "command with subcommand",
			args: []string{"git", "log", "--graph"},
			want: Command{Base: "git", Sub: "log", Args: []string{"--graph"}},
		},
		{
			name: "command path uses basename",
			args: []string{filepath.Join("usr", "bin", "less"), "-F"},
			want: Command{Base: "less", Args: []string{"-F"}},
		},
		{
			name: "separator before command",
			args: []string{"--", "less", "-F"},
			want: Command{Base: "less", Args: []string{"-F"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCommand(tt.args)
			if err != nil {
				t.Fatalf("ParseCommand(%v) error = %v", tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseCommand(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestParseCommandRequiresCommandName(t *testing.T) {
	tests := [][]string{
		nil,
		{"--"},
		{"--help"},
		{"-F", "less"},
	}
	for _, args := range tests {
		if _, err := ParseCommand(args); err == nil {
			t.Errorf("ParseCommand(%v) error = nil, want error", args)
		}
	}
}

func TestResolveFlags(t *testing.T) {
	options := []docs.Option{
		{Short: "-F", Long: "--quit-if-one-screen", Description: "quit if one screen"},
		{Short: "-S", Long: "--chop-long-lines", Description: "chop long lines"},
		{Short: "-R", Long: "--RAW-CONTROL-CHARS", Description: "raw control characters"},
		{Short: "-X", Long: "--no-init", Description: "no terminal initialization"},
		{Short: "-r", Long: "--raw-control-chars", Description: "raw control characters including unsafe"},
		{Short: "-n", Long: "--line-numbers", Description: "show line numbers", TakesValue: true},
		{Long: "--output", Description: "write output to a file", TakesValue: true},
		{Long: "--color", Description: "colorize output", OptionalValue: true},
		{Long: "-path", Description: "file name matches pattern", TakesValue: true},
	}
	tests := []struct {
		name string
		args []string
		want []Flag
	}{
		{
			name: "combined short flags",
			args: []string{"less", "-FSRX"},
			want: []Flag{
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
				{Name: "-S, --chop-long-lines", Description: "chop long lines", Documented: true},
				{Name: "-R, --RAW-CONTROL-CHARS", Description: "raw control characters", Documented: true},
				{Name: "-X, --no-init", Description: "no terminal initialization", Documented: true},
			},
		},
		{
			name: "short flags are case sensitive",
			args: []string{"less", "-r", "-R"},
			want: []Flag{
				{Name: "-r, --raw-control-chars", Description: "raw control characters including unsafe", Documented: true},
				{Name: "-R, --RAW-CONTROL-CHARS", Description: "raw control characters", Documented: true},
			},
		},
		{
			name: "long aliases",
			args: []string{"less", "--quit-if-one-screen", "-X"},
			want: []Flag{
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
				{Name: "-X, --no-init", Description: "no terminal initialization", Documented: true},
			},
		},
		{
			name: "attached short value is not split",
			args: []string{"less", "-n42", "-F"},
			want: []Flag{
				{Name: "-n, --line-numbers", Description: "show line numbers", Documented: true, TakesValue: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "separate short value is skipped",
			args: []string{"less", "-n", "42", "-F"},
			want: []Flag{
				{Name: "-n, --line-numbers", Description: "show line numbers", Documented: true, TakesValue: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "long option equals value",
			args: []string{"less", "--output=file", "-F"},
			want: []Flag{
				{Name: "--output", Description: "write output to a file", Documented: true, TakesValue: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "optional value does not consume the next argument",
			args: []string{"less", "--color", "always", "-F"},
			want: []Flag{
				{Name: "--color", Description: "colorize output", Documented: true, OptionalValue: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "single dash long option",
			args: []string{"find", "-path", "pattern", "-F"},
			want: []Flag{
				{Name: "-path", Description: "file name matches pattern", Documented: true, TakesValue: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "duplicate flags are explained once",
			args: []string{"less", "-F", "--quit-if-one-screen", "-F"},
			want: []Flag{
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "unknown flags",
			args: []string{"less", "-z", "--mystery"},
			want: []Flag{
				{Name: "-z"},
				{Name: "--mystery"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := ParseCommand(tt.args)
			if err != nil {
				t.Fatalf("ParseCommand(%v) error = %v", tt.args, err)
			}
			got := Resolve(cmd, options)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestResolveWithoutFlagsListsDocumentedOptions(t *testing.T) {
	options := []docs.Option{
		{Short: "-F", Long: "--quit-if-one-screen", Description: "quit if one screen"},
		{Short: "-S", Long: "--chop-long-lines", Description: "chop long lines"},
	}
	cmd, err := ParseCommand([]string{"less"})
	if err != nil {
		t.Fatal(err)
	}
	got := Resolve(cmd, options)
	want := []Flag{
		{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
		{Name: "-S, --chop-long-lines", Description: "chop long lines", Documented: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Resolve(less) = %+v, want %+v", got, want)
	}
}

func TestParseCommandLinePipeline(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []Command
	}{
		{
			name: "pipeline",
			line: "curl -fsSL https://example.com | jq -r .name",
			want: []Command{
				{Base: "curl", Args: []string{"-fsSL", "https://example.com"}},
				{Base: "jq", Args: []string{"-r", ".name"}},
			},
		},
		{
			name: "quoted placeholder argument",
			line: `docker ps --format '{{.Names}}\t{{.Ports}}'`,
			want: []Command{
				{Base: "docker", Sub: "ps", Args: []string{"--format", `{{.Names}}\t{{.Ports}}`}},
			},
		},
		{
			name: "pipeline with control operators",
			line: "echo hi | grep -q hi && ls -la",
			want: []Command{
				{Base: "echo", Sub: "hi"},
				{Base: "grep", Args: []string{"-q", "hi"}},
				{Base: "ls", Args: []string{"-la"}},
			},
		},
		{
			name: "placeholder path",
			line: "find {{path}} -type f",
			want: []Command{
				{Base: "find", Args: []string{"{{path}}", "-type", "f"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCommandLine(tt.line)
			if err != nil {
				t.Fatalf("ParseCommandLine(%q) error = %v", tt.line, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseCommandLine(%q) = %+v, want %+v", tt.line, got, tt.want)
			}
		})
	}
}

func TestParseCommandLineRejectsMissingOrInvalidInput(t *testing.T) {
	tests := []string{"", "   ", "echo 'unterminated"}
	for _, line := range tests {
		if _, err := ParseCommandLine(line); err == nil {
			t.Errorf("ParseCommandLine(%q) error = nil, want error", line)
		}
	}
}

func TestParseInvocation(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []Command
	}{
		{
			name: "direct arguments",
			args: []string{"grep", "-rn", "foo|bar", "file"},
			want: []Command{
				{Base: "grep", Args: []string{"-rn", "foo|bar", "file"}},
			},
		},
		{
			name: "single quoted command line",
			args: []string{"curl -s https://example.com | jq -r .name"},
			want: []Command{
				{Base: "curl", Args: []string{"-s", "https://example.com"}},
				{Base: "jq", Args: []string{"-r", ".name"}},
			},
		},
		{
			name: "pipeline passed as separate tokens",
			args: []string{"curl", "-s", "https://example.com", "|", "jq", "-r", ".name"},
			want: []Command{
				{Base: "curl", Args: []string{"-s", "https://example.com"}},
				{Base: "jq", Args: []string{"-r", ".name"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseInvocation(tt.args)
			if err != nil {
				t.Fatalf("ParseInvocation(%v) error = %v", tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseInvocation(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestResolveCopiesArgumentMetadata(t *testing.T) {
	options := []docs.Option{{
		Short:         "-c",
		Long:          "--color",
		Description:   "colorize output",
		TakesValue:    true,
		ValueName:     "WHEN",
		Values:        []string{"always", "auto", "never"},
		ValueKind:     docs.ValueKindPattern,
		OptionalValue: false,
	}}
	cmd, err := ParseCommand([]string{"tool", "--color"})
	if err != nil {
		t.Fatal(err)
	}
	got := Resolve(cmd, options)
	want := []Flag{{
		Name:        "-c, --color",
		Description: "colorize output",
		Documented:  true,
		TakesValue:  true,
		ValueName:   "WHEN",
		Values:      []string{"always", "auto", "never"},
		ValueKind:   docs.ValueKindPattern,
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Resolve() = %+v, want %+v", got, want)
	}
}

func TestFlagLine(t *testing.T) {
	tests := []struct {
		name  string
		flag  Flag
		brief bool
		want  string
	}{
		{
			name: "flag without value",
			flag: Flag{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			want: "-F, --quit-if-one-screen: quit if one screen",
		},
		{
			name: "required value and kind",
			flag: Flag{
				Name: "-o, --output", Description: "write output to FILE", Documented: true,
				TakesValue: true, ValueName: "FILE", ValueKind: docs.ValueKindFile,
			},
			want: "-o, --output=FILE: write output to FILE (accepts: file)",
		},
		{
			name: "optional value with choices",
			flag: Flag{
				Name: "--color", Description: "colorize output", Documented: true,
				OptionalValue: true, ValueName: "WHEN", Values: []string{"always", "auto", "never"},
			},
			want: "--color[=WHEN]: colorize output (choices: always, auto, never)",
		},
		{
			name: "value kind placeholder",
			flag: Flag{
				Name: "-o, --output", Description: "write output", Documented: true,
				TakesValue: true, ValueKind: docs.ValueKindPath,
			},
			want: "-o, --output=<path>: write output (accepts: path)",
		},
		{
			name: "missing value name falls back to VALUE",
			flag: Flag{
				Name: "-n, --line-numbers", Description: "show line numbers", Documented: true,
				TakesValue: true,
			},
			want: "-n, --line-numbers=VALUE: show line numbers",
		},
		{
			name: "brief keeps only first sentence",
			flag: Flag{
				Name: "-F, --quit-if-one-screen", Documented: true,
				Description: "Quit if one screen. Also see the environment variable.",
			},
			brief: true,
			want:  "-F, --quit-if-one-screen: Quit if one screen.",
		},
		{
			name: "no description",
			flag: Flag{Name: "-x", Documented: true},
			want: "-x: no description in local documentation",
		},
		{
			name: "undocumented",
			flag: Flag{Name: "-z"},
			want: "-z: no local documentation found",
		},
		{
			name: "choices without description",
			flag: Flag{
				Name: "-c", Documented: true, OptionalValue: true, ValueName: "WHEN",
				Values: []string{"always", "never"},
			},
			want: "-c[=WHEN]: (choices: always, never)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.flag.Line(tt.brief); got != tt.want {
				t.Errorf("Line(%v) = %q, want %q", tt.brief, got, tt.want)
			}
		})
	}
}

func TestFirstSentence(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"Causes less to exit. Also see the manual.", "Causes less to exit."},
		{"Use a short name, e.g. foo, for the entry. The next sentence stays out.", "Use a short name, e.g. foo, for the entry."},
		{"No sentence punctuation here", "No sentence punctuation here"},
		{"First question? Second sentence.", "First question?"},
		{"Version 3.5 is required. Later versions work.", "Version 3.5 is required."},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := FirstSentence(tt.text); got != tt.want {
				t.Errorf("FirstSentence(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}
