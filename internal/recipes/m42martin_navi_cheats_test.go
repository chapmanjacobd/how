package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestM42MartinNaviCheatsRecipeTricksRank covers commands harvested from
// m42martin/navi-cheats. Queries are written the way a reader would ask for
// the operation.
func TestM42MartinNaviCheatsRecipeTricksRank(t *testing.T) {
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
			name:     "persistent readline vi mode",
			platform: "linux",
			shell:    "bash",
			query:    "persistently enable vi editing mode for bash readline",
			want:     "echo 'set editing-mode vi' >> ~/.inputrc",
		},
		{
			name:     "unicode by code point",
			platform: "linux",
			shell:    "bash",
			query:    "assign a unicode character to a variable from its code point",
			want:     "{{name}}=$'\\U{{codepoint}}'",
		},
		{
			name:     "open files in tabs",
			platform: "linux",
			shell:    "bash",
			query:    "open several files in separate vim tabs",
			want:     "vim -p {{file1}} {{file2}}",
		},
		{
			name:     "update installed cargo packages",
			platform: "linux",
			shell:    "bash",
			query:    "update every installed cargo binary",
			want:     "cargo install-update --all",
		},
		{
			name:     "set vim window height",
			platform: "linux",
			shell:    "bash",
			query:    "set the current vim window height",
			want:     "vim -c 'resize {{height}}'",
		},
		{
			name:     "set vertical split width",
			platform: "linux",
			shell:    "bash",
			query:    "set the width of the current vertical vim split",
			want:     "vim -c 'vertical resize {{width}}'",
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
