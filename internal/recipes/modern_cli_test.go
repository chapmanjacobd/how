package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestModernCLIRecipeTricksRank covers the quality-of-life replacements for
// staple tools that the setup notes install.
func TestModernCLIRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"list files with icons and git status", "eza --icons"},
		{"show a directory tree with eza", "eza --tree"},
		{"show a file with syntax highlighting", "bat {{path}}"},
		{"print a file with bat without line numbers", "bat --plain"},
		{"find hidden and ignored files with fd", "fd --hidden --no-ignore"},
		{"search hidden and ignored files with ripgrep", "rg --hidden --no-ignore"},
		{"fuzzy find a file with a preview", "fzf --preview"},
		{"jump to a frequently used directory", "z {{directory}}"},
		{"list zoxide directories by rank", "zoxide query --list"},
		{"use delta as the git diff pager", "core.pager delta"},
		{"show system usage with btop", "btop"},
		{"show disk usage with dust", "dust"},
		{"show disk free space with duf", "duf"},
		{"list processes with procs", "procs"},
		{"replace text in a file with sd", "sd '{{pattern}}'"},
		{"benchmark a command with hyperfine", "hyperfine"},
		{"trust the direnv file in the current directory", "direnv allow"},
		{"search shell history with atuin", "atuin search"},
		{"open a terminal ui for git", "lazygit"},
		{"open a terminal ui for docker", "lazydocker"},
		{"browse files in the terminal with yazi", "yazi"},
		{"start a terminal multiplexer with zellij", "zellij"},
		{"choose an option in a shell script with gum", "gum choose"},
		{"install a python cli tool with pipx", "pipx install {{package}}"},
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

// TestShellInitRecipeTricksRank covers the shell hooks that enable the modern
// CLI replacements in bash, zsh, and fish.
func TestShellInitRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		shell string
		query string
		want  string
	}{
		{"bash", "enable zoxide directory jumping in bash", "zoxide init bash"},
		{"bash", "enable the starship prompt in bash", "starship init bash"},
		{"bash", "enable direnv in bash", "direnv hook bash"},
		{"bash", "enable atuin history search in bash", "atuin init bash"},
		{"zsh", "enable zoxide directory jumping in zsh", "zoxide init zsh"},
		{"zsh", "enable the starship prompt in zsh", "starship init zsh"},
		{"zsh", "enable direnv in zsh", "direnv hook zsh"},
		{"zsh", "enable atuin history search in zsh", "atuin init zsh"},
		{"fish", "enable zoxide directory jumping in fish", "zoxide init fish"},
		{"fish", "enable the starship prompt in fish", "starship init fish"},
		{"fish", "enable direnv in fish", "direnv hook fish"},
		{"fish", "install a fish plugin with fisher", "fisher install {{plugin}}"},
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
