package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestHowShellHookRecipeTricksRank covers the shell integration commands from
// how's own README, including the fzf picker variants.
func TestHowShellHookRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		shell string
		query string
		want  string
	}{
		{"bash", "install the how shell widget in bash", `eval "$(how init bash)"`},
		{"bash", "install the how shell widget with fzf picking in bash", `eval "$(how init bash --pick)"`},
		{"bash", "install how completions in bash", `eval "$(how completions bash)"`},
		{"zsh", "install the how shell widget in zsh", `eval "$(how init zsh)"`},
		{"zsh", "install the how shell widget with fzf picking in zsh", `eval "$(how init zsh --pick)"`},
		{"zsh", "install how completions in zsh", `eval "$(how completions zsh)"`},
		{"fish", "install the how shell widget in fish", `how init fish | source`},
		{"fish", "install the how shell widget with fzf picking in fish", `how init fish --pick | source`},
		{"fish", "install how completions in fish", `how completions fish | source`},
		{"powershell", "install the how shell widget in powershell", `how init powershell | Out-String | Invoke-Expression`},
		{"powershell", "install the how shell widget with fzf picking in powershell", `how init powershell --pick | Out-String | Invoke-Expression`},
		{"powershell", "install how completions in powershell", `how completions powershell | Out-String | Invoke-Expression`},
	}
	for _, tt := range tests {
		t.Run(tt.shell+"/"+tt.query, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, "linux", tt.shell)
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}

// TestHowFZFPickerRecipeTricksRank covers picking from several how results
// with fzf.
func TestHowFZFPickerRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"pipe several how results into fzf", `how -n 5 "{{query}}" | fzf`},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}
