// Package recipes embeds the curated command reference table that supplements
// the tldr pages.
package recipes

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

//go:embed recipes.json
var files embed.FS

//go:generate go run ./cmd/cleanrecipes

// Load returns the built-in recipes.
func Load() ([]index.Entry, error) {
	data, err := files.ReadFile("recipes.json")
	if err != nil {
		return nil, err
	}
	var entries []index.Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse recipes.json: %w", err)
	}
	for i := range entries {
		entries[i].Recipe = true
		if entries[i].Platform == "" {
			entries[i].Platform = "common"
		}
		entries[i].Source = "how recipe book"
		if entries[i].Title == "" || entries[i].Description == "" || entries[i].Command == "" {
			return nil, fmt.Errorf("recipe %d is missing a title, description, or command", i)
		}
		if !ValidShell(entries[i].Shell) {
			return nil, fmt.Errorf("recipe %d has unsupported shell %q", i, entries[i].Shell)
		}
	}
	return entries, nil
}

// ValidShell reports whether value is a supported recipe shell or a
// comma-separated combination of supported shells.
func ValidShell(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "common", "posix", "bash", "zsh", "fish":
		default:
			return false
		}
	}
	return true
}
