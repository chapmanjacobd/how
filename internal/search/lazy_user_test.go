package search

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

func TestRecipesHandleMoreLazyRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash").WithDisplayServer("x11")

	tests := []struct {
		query string
		want  string
	}{
		{"memory usage", "free -h"},
		{"cpu info", "lscpu"},
		{"top processes", "top -b -n 1 | head -n 20"},
		{"open ports", "ss -tulpn"},
		{"wifi networks", "nmcli device wifi list"},
		{"local ip", "hostname -I"},
		{"system log", "journalctl -f"},
		{"hostname", "hostnamectl"},
		{"uptime", "uptime"},
		{"screenshot", "import -window root {{destination}}"},
		{"copy clipboard", "xclip -selection clipboard < {{path}}"},
		{"sha256 file", "sha256sum {{path}}"},
		{"random password", "tr -dc 'A-Za-z0-9' </dev/urandom | head -c {{count}}"},
		{"weather", "curl -s 'wttr.in/?format=3'"},
		{"disk usage", "du -h --max-depth=1 {{path}} | sort -hr"},
		{"show disk usage", "du -h --max-depth=1 {{path}} | sort -hr"},
		{"show hostname", "hostnamectl"},
		{"list files", "ls {{path}}"},
		{"undo git", "git reset --soft HEAD~1"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
