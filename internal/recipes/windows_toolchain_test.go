package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestWindowsToolchainCommandsRank covers Chocolatey, Scoop, rbenv, tfenv,
// and desktop notification recipes. Queries are written the way a reader would
// ask for the operation.
func TestWindowsToolchainCommandsRank(t *testing.T) {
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
			name:     "choco install package",
			platform: "windows",
			shell:    "cmd",
			query:    "install a chocolatey package",
			want:     "choco install {{package}}",
		},
		{
			name:     "choco upgrade all",
			platform: "windows",
			shell:    "cmd",
			query:    "upgrade all chocolatey packages",
			want:     "choco upgrade all",
		},
		{
			name:     "choco list local packages",
			platform: "windows",
			shell:    "cmd",
			query:    "list locally installed chocolatey packages",
			want:     "choco list --local-only",
		},
		{
			name:     "rbenv list latest versions",
			platform: "linux",
			shell:    "bash",
			query:    "list the latest ruby versions with rbenv",
			want:     "rbenv install -l",
		},
		{
			name:     "rbenv install version",
			platform: "linux",
			shell:    "bash",
			query:    "install a ruby version with rbenv",
			want:     "rbenv install {{version}}",
		},
		{
			name:     "rbenv set global version",
			platform: "linux",
			shell:    "bash",
			query:    "set the global ruby version with rbenv",
			want:     "rbenv global {{version}}",
		},
		{
			name:     "tfenv install version",
			platform: "linux",
			shell:    "bash",
			query:    "install a terraform version with tfenv",
			want:     "tfenv install {{version}}",
		},
		{
			name:     "tfenv switch version",
			platform: "linux",
			shell:    "bash",
			query:    "select terraform version with tfenv",
			want:     "tfenv use {{version}}",
		},
		{
			name:     "send desktop notification",
			platform: "linux",
			shell:    "bash",
			query:    "send a desktop notification",
			want:     "notify-send '{{title}}' '{{message}}'",
		},
		{
			name:     "notify when command finishes",
			platform: "linux",
			shell:    "bash",
			query:    "send a notification after a long command finishes",
			want:     "{{command}}; notify-send",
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

// TestScoopUpdateRank checks that refreshing Scoop itself and
// its buckets resolves to the bare command, while upgrading installed apps
// still resolves to the --all form. Exact matching keeps "scoop update --all"
// from satisfying the bare-command expectation.
func TestScoopUpdateRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "update scoop itself",
			query: "update scoop itself and its buckets",
			want:  "scoop update",
		},
		{
			name:  "update all scoop packages",
			query: "update all scoop packages",
			want:  "scoop update --all",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, "windows", "cmd")
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
