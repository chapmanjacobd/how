package recipes

import "testing"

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
		seen[entry.Command] = true
	}
	if len(seen) < len(entries)-2 {
		t.Errorf("only %d unique commands for %d entries", len(seen), len(entries))
	}
}
