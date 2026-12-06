package search

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

func TestRecipesRankCommonRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	tests := []struct {
		query string
		want  string
	}{
		{"find files larger than 100mb", "find {{path}} -type f -size +{{size}}"},
		{"list files modified in the last 7 days", "find {{path}} -type f -mtime -{{days}}"},
		{"show disk usage sorted by size", "du -h --max-depth=1 {{path}} | sort -hr"},
		{"follow a log file", "tail -f {{path}}"},
		{"search text in a folder", "grep -rn -- {{pattern}} {{path}}"},
		{"replace a string in all files recursively", "grep -rl -- {{old}} {{path}}"},
		{"replace foo with bar in ./src", "grep -rl -- {{old}} {{path}}"},
		{"download https://example.com/file.zip to file.zip", "curl"},
		{"search for TODO in ./src", "grep -rn --"},
		{"list open ports", "ss -tulpn"},
		{"find the process using port 8080", "lsof -i :{{port}}"},
		{"make a file executable", "chmod +x {{path}}"},
		{"record the screen", "ffmpeg -f x11grab"},
		{"compress an image", "magick {{path}} -quality 80"},
		{"convert png to jpg", "magick {{path}} {{destination}}"},
		{"rename all jpg files to png", "for f in *.{{old_ext}}"},
		{"show the public ip address", "curl -s https://ifconfig.me"},
		{"show current weather", "wttr.in"},
		{"search commit messages for a word", "git log --oneline --grep={{pattern}}"},
		{"undo the last git commit but keep changes", "git reset --soft HEAD~1"},
		{"list container names", "docker ps --format"},
		{"list all container hostnames", "docker inspect"},
		{"compress a pdf", "gs -sDEVICE=pdfwrite"},
		{"generate a random password", "openssl rand"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if !strings.Contains(results[0].Entry.Command, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}
