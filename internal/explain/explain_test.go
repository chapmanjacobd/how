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
				{Name: "-n, --line-numbers", Description: "show line numbers", Documented: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "separate short value is skipped",
			args: []string{"less", "-n", "42", "-F"},
			want: []Flag{
				{Name: "-n, --line-numbers", Description: "show line numbers", Documented: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "long option equals value",
			args: []string{"less", "--output=file", "-F"},
			want: []Flag{
				{Name: "--output", Description: "write output to a file", Documented: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "optional value does not consume the next argument",
			args: []string{"less", "--color", "always", "-F"},
			want: []Flag{
				{Name: "--color", Description: "colorize output", Documented: true},
				{Name: "-F, --quit-if-one-screen", Description: "quit if one screen", Documented: true},
			},
		},
		{
			name: "single dash long option",
			args: []string{"find", "-path", "pattern", "-F"},
			want: []Flag{
				{Name: "-path", Description: "file name matches pattern", Documented: true},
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
