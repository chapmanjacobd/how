package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestThoughtbotTILRecipeTricksRank covers command-line tips harvested from
// thoughtbot/til. The tests use the platform and shell a reader would use when
// following the TIL.
func TestThoughtbotTILRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		platform string
		shell    string
		query    string
		want     string
	}{
		{
			name:     "git file from another branch",
			platform: "linux",
			shell:    "bash",
			query:    "use a file from another branch",
			want:     "git checkout {{branch}} -- {{path}}",
		},
		{
			name:     "git squash branch",
			platform: "linux",
			shell:    "bash",
			query:    "squash all commits from a branch before merging",
			want:     "git merge --squash {{branch}}",
		},
		{
			name:     "git rewrite commits before branch point",
			platform: "linux",
			shell:    "bash",
			query:    "rewrite commits before a branch point",
			want:     "git rebase -i {{base}}",
		},
		{
			name:     "git osx keychain credentials",
			platform: "osx",
			shell:    "bash",
			query:    "cache github https credentials on mac",
			want:     "git config --global credential.helper osxkeychain",
		},
		{
			name:     "docker compose one-off command",
			platform: "linux",
			shell:    "bash",
			query:    "run a one-off command in a new container",
			want:     "docker compose run --rm {{service}} {{command}}",
		},
		{
			name:     "rails bind all interfaces",
			platform: "linux",
			shell:    "bash",
			query:    "make the rails server listen on all interfaces",
			want:     "rails server --binding 0.0.0.0 --port {{port}}",
		},
		{
			name:     "vim side by side diff",
			platform: "linux",
			shell:    "bash",
			query:    "compare two files side by side in vim",
			want:     "vimdiff {{path}} {{destination}}",
		},
		{
			name:     "vim profile startup",
			platform: "linux",
			shell:    "bash",
			query:    "profile vim startup",
			want:     "vim -c 'profile start vim.log'",
		},
		{
			name:     "vim replace across buffers",
			platform: "linux",
			shell:    "bash",
			query:    "search and replace across multiple files in vim",
			want:     "bufdo %s/{{pattern}}/{{replacement}}/ge",
		},
		{
			name:     "brew installed formula versions",
			platform: "osx",
			shell:    "bash",
			query:    "show installed versions of a homebrew formula",
			want:     "brew info {{formula}}",
		},
		{
			name:     "tidy html errors",
			platform: "linux",
			shell:    "bash",
			query:    "check html files for errors with tidy",
			want:     "tidy -qe",
		},
		{
			name:     "bash interactive command",
			platform: "linux",
			shell:    "bash",
			query:    "run a command in an interactive bash shell",
			want:     "bash -ic '{{command}}'",
		},
		{
			name:     "git force push rewritten branch",
			platform: "linux",
			shell:    "bash",
			query:    "force push a rewritten branch to its remote",
			want:     "git push -f origin {{branch}}",
		},
		{
			name:     "git commits not on remote branch",
			platform: "linux",
			shell:    "bash",
			query:    "list commits on the current branch that are not on the remote",
			want:     "git log origin/{{branch}}..",
		},
		{
			name:     "vim open matching files as buffers",
			platform: "linux",
			shell:    "bash",
			query:    "open every file with an extension as a vim buffer",
			want:     "vim *.{{ext}}",
		},
		{
			name:     "brew switch formula version",
			platform: "osx",
			shell:    "bash",
			query:    "switch to an installed homebrew formula version",
			want:     "brew switch {{formula}} {{version}}",
		},
		{
			name:     "thin start rails app",
			platform: "linux",
			shell:    "bash",
			query:    "start a rails application with thin instead of webrick",
			want:     "thin start",
		},
		{
			name:     "boot2docker vm ip",
			platform: "linux",
			shell:    "bash",
			query:    "print the ip address of the boot2docker vm",
			want:     "boot2docker ip",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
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
