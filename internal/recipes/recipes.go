// Package recipes embeds the curated command reference table that supplements
// the tldr pages.
package recipes

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

//go:embed recipes.json
var files embed.FS

//go:generate go run ./cmd/cleanrecipes

// Fingerprint identifies the embedded recipe book. It is part of the index
// cache name so upgrading how rebuilds an index that was built from older
// recipes, even when the downloaded snapshots have not changed.
func Fingerprint() string {
	return fingerprint
}

var fingerprint = func() string {
	data, err := files.ReadFile("recipes.json")
	if err != nil {
		return "unknown"
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}()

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
		if !ValidPlatform(entries[i].Platform) {
			return nil, fmt.Errorf("recipe %d has unsupported platform %q", i, entries[i].Platform)
		}
		if !ValidDisplayServer(entries[i].DisplayServer) {
			return nil, fmt.Errorf("recipe %d has unsupported display server %q", i, entries[i].DisplayServer)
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
		case "common", "posix", "bash", "zsh", "fish", "powershell", "cmd":
		default:
			return false
		}
	}
	return true
}

// ValidPlatform reports whether value is a supported recipe platform or a
// comma-separated combination of platforms. "unix" covers Linux, macOS, and
// the BSDs without naming each one.
func ValidPlatform(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "common", "unix", "linux", "osx", "windows", "android", "freebsd", "netbsd", "openbsd", "sunos":
		default:
			return false
		}
	}
	return true
}

// ValidDisplayServer reports whether value is a supported recipe display
// server or a comma-separated combination of supported display servers.
func ValidDisplayServer(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "common", "x11", "wayland":
		default:
			return false
		}
	}
	return true
}
