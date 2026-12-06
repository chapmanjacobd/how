package recipes

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(entries) < 100 {
		t.Errorf("len(entries) = %d, want at least 100", len(entries))
	}

	seen := make(map[string]bool)
	for _, entry := range entries {
		if !entry.Recipe {
			t.Errorf("entry %q is not marked as a recipe", entry.Title)
		}
		if entry.Platform != "common" {
			t.Errorf("entry %q platform = %q", entry.Title, entry.Platform)
		}
		if !ValidShell(entry.Shell) {
			t.Errorf("entry %q has unsupported shell %q", entry.Title, entry.Shell)
		}
		seenKeywords := make(map[string]bool, len(entry.Keywords))
		for _, keyword := range entry.Keywords {
			if keyword == "" {
				t.Errorf("entry %q has an empty keyword", entry.Title)
				continue
			}
			if strings.Join(strings.Fields(keyword), " ") != keyword {
				t.Errorf("entry %q keyword %q has non-normalized whitespace", entry.Title, keyword)
			}
			key := strings.ToLower(keyword)
			if seenKeywords[key] {
				t.Errorf("entry %q has duplicate keyword %q", entry.Title, keyword)
			}
			seenKeywords[key] = true
		}
		seen[entry.Command] = true
	}
	if len(seen) < len(entries)-2 {
		t.Errorf("only %d unique commands for %d entries", len(seen), len(entries))
	}
}
