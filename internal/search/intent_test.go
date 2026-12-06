package search

import "testing"

func TestIntentTextStripsValues(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"replace foo with bar in ./src", "replace in"},
		{"rename all jpg files to png", "rename"},
		{"find files larger than 100mb in /var", "find files larger than in"},
		{"download https://example.com/a.zip to file.zip", "download to"},
		{"check if port 8080 is open on example.com", "check if port is open on"},
		{`search for "foo bar" in ./src`, "search in"},
		{"search for TODO in ./src", "search in"},
	}
	for _, tt := range tests {
		if got := intentText(tt.query); got != tt.want {
			t.Errorf("intentText(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}
