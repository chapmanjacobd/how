package search

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestShellFiltering(t *testing.T) {
	entries := []index.Entry{
		{Title: "echo", Description: "Common recipe", Command: "echo common", Platform: "common", Recipe: true},
		{Title: "for", Description: "Posix recipe", Command: "for f in *; do echo $f; done", Platform: "common", Shell: "posix", Recipe: true},
		{Title: "shopt", Description: "Bash recipe", Command: "shopt -s globstar", Platform: "common", Shell: "bash", Recipe: true},
		{Title: "setopt", Description: "Zsh recipe", Command: "setopt extendedglob", Platform: "common", Shell: "zsh", Recipe: true},
		{Title: "fish_add_path", Description: "Fish recipe", Command: "fish_add_path ~/bin", Platform: "common", Shell: "fish", Recipe: true},
		{Title: "ls", Description: "Nushell recipe", Command: "ls | where size > 1mb", Platform: "common", Shell: "nushell", Recipe: true},
		{Title: "each", Description: "Elvish recipe", Command: "put foo | each {|x| echo $x }", Platform: "common", Shell: "elvish", Recipe: true},
		{Title: "aliases", Description: "Xonsh recipe", Command: "aliases['ll'] = 'ls -la'", Platform: "common", Shell: "xonsh", Recipe: true},
		{Title: "foreach", Description: "Murex recipe", Command: "%[a b c] | foreach x { out $x }", Platform: "common", Shell: "murex", Recipe: true},
		{Title: "shopt", Description: "Bash and zsh recipe", Command: "printf '%s\\n' \"$PATH\"", Platform: "common", Shell: "bash,zsh", Recipe: true},
		{Title: "Get-ChildItem", Description: "PowerShell recipe", Command: "Get-ChildItem", Platform: "common", Shell: "powershell", Recipe: true},
		{Title: "dir", Description: "Cmd recipe", Command: "dir", Platform: "common", Shell: "cmd", Recipe: true},
	}
	idx := &index.Index{Entries: entries}

	tests := []struct {
		shell string
		want  []string
	}{
		{"bash", []string{"echo common", "for f in *; do echo $f; done", "shopt -s globstar", "printf '%s\\n' \"$PATH\""}},
		{"zsh", []string{"echo common", "for f in *; do echo $f; done", "setopt extendedglob", "printf '%s\\n' \"$PATH\""}},
		{"fish", []string{"echo common", "fish_add_path ~/bin"}},
		{"nushell", []string{"echo common", "ls | where size > 1mb"}},
		{"nu", []string{"echo common", "ls | where size > 1mb"}},
		{"elvish", []string{"echo common", "put foo | each {|x| echo $x }"}},
		{"xonsh", []string{"echo common", "aliases['ll'] = 'ls -la'"}},
		{"murex", []string{"echo common", "%[a b c] | foreach x { out $x }"}},
		{"posix", []string{"echo common", "for f in *; do echo $f; done"}},
		{"powershell", []string{"echo common", "Get-ChildItem"}},
		{"pwsh", []string{"echo common", "Get-ChildItem"}},
		{"cmd", []string{"echo common", "dir"}},
		{"common", []string{"echo common"}},
		{"", []string{"echo common", "for f in *; do echo $f; done"}},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			s := New(idx, nil, "linux", tt.shell)
			results := s.Search("recipe", 20)
			got := make(map[string]bool, len(results))
			for _, result := range results {
				got[result.Entry.Command] = true
			}
			if len(got) != len(tt.want) {
				t.Fatalf("shell %q commands = %v, want %v", tt.shell, got, tt.want)
			}
			for _, command := range tt.want {
				if !got[command] {
					t.Errorf("shell %q commands = %v, missing %q", tt.shell, got, command)
				}
			}
		})
	}
}
