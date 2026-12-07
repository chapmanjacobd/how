package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestPackageCountCommandsRank covers package counting, repository-root
// diffs, and Cloud Foundry network recipes. Queries are written the way a
// reader would ask for the operation.
func TestPackageCountCommandsRank(t *testing.T) {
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
			name:     "all files long format newest first",
			platform: "linux",
			shell:    "bash",
			query:    "list all files with details sorted by modification time newest first",
			want:     "ls -alt",
		},
		{
			name:     "count debian packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed apt packages",
			want:     "apt list --installed 2>/dev/null | tail -n +2 | wc -l",
		},
		{
			name:     "count arch packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed pacman packages",
			want:     "pacman -Qq | wc -l",
		},
		{
			name:     "count fedora packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed fedora dnf packages",
			want:     "dnf -q list installed 2>/dev/null | tail -n +2 | wc -l",
		},
		{
			name:     "count rpm packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed fedora rpm packages",
			want:     "rpm -qa | wc -l",
		},
		{
			name:     "count alpine packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed alpine packages",
			want:     "apk info | wc -l",
		},
		{
			name:     "diff from repository root",
			platform: "linux",
			shell:    "bash",
			query:    "show a git diff from the repository root for a path",
			want:     "git -C \"$(git rev-parse --show-toplevel)\" diff {{path}}",
		},
		{
			name:     "count python packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed python packages",
			want:     "pip list --format=freeze | wc -l",
		},
		{
			name:     "count freebsd packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed freebsd packages",
			want:     "pkg info | wc -l",
		},
		{
			name:     "count void packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed void linux packages",
			want:     "xbps-query -l | wc -l",
		},
		{
			name:     "count gentoo packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed gentoo packages",
			want:     "qlist -I | wc -l",
		},
		{
			name:     "count solus packages",
			platform: "linux",
			shell:    "bash",
			query:    "count installed solus packages",
			want:     "eopkg list-installed | wc -l",
		},
		{
			name:     "network policy destination apps",
			platform: "linux",
			shell:    "bash",
			query:    "list the destination apps of network policies for one source app",
			want:     "cf network-policies | grep '^{{source}}' | awk '{print $2}' | uniq",
		},
		{
			name:     "network policy protocols",
			platform: "linux",
			shell:    "bash",
			query:    "list the protocols allowed from one source app to one destination app",
			want:     "cf network-policies | grep '^{{source}}' | grep '{{destination}}' | awk '{print $3}' | uniq",
		},
		{
			name:     "network policy ports",
			platform: "linux",
			shell:    "bash",
			query:    "list the ports allowed from one source app to one destination app",
			want:     "cf network-policies | grep '^{{source}}' | grep '{{destination}}' | awk '{print $4}' | uniq",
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
