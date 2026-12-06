// Package xdg resolves the XDG base directories used by how.
package xdg

import (
	"os"
	"path/filepath"
	"strings"
)

// Paths holds the XDG base directories for the current user.
type Paths struct {
	ConfigHome string
	DataHome   string
	CacheHome  string
	StateHome  string
}

// FromEnv resolves the XDG base directories from the environment, falling
// back to the locations recommended by the XDG Base Directory Specification.
// Relative values are ignored, as the specification requires.
func FromEnv() Paths {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}

	return Paths{
		ConfigHome: envPath("XDG_CONFIG_HOME", filepath.Join(home, ".config")),
		DataHome:   envPath("XDG_DATA_HOME", filepath.Join(home, ".local", "share")),
		CacheHome:  envPath("XDG_CACHE_HOME", filepath.Join(home, ".cache")),
		StateHome:  envPath("XDG_STATE_HOME", filepath.Join(home, ".local", "state")),
	}
}

func envPath(name, fallback string) string {
	value := os.Getenv(name)
	if value == "" || !filepath.IsAbs(value) {
		return fallback
	}
	return filepath.Clean(value)
}

// ConfigFile is the path of how's configuration file.
func (p Paths) ConfigFile() string {
	return filepath.Join(p.ConfigHome, "how", "config.toml")
}

// DataDir is how's data directory.
func (p Paths) DataDir() string {
	return filepath.Join(p.DataHome, "how")
}

// CacheDir is how's cache directory.
func (p Paths) CacheDir() string {
	return filepath.Join(p.CacheHome, "how")
}

// StateDir is how's state directory.
func (p Paths) StateDir() string {
	return filepath.Join(p.StateHome, "how")
}

// ModelDir is the data directory for a named model.
func (p Paths) ModelDir(model string) string {
	return filepath.Join(p.DataDir(), "models", safeName(model))
}

// IndexFile is the data path for a named index.
func (p Paths) IndexFile(name string) string {
	return filepath.Join(p.DataDir(), "index", safeName(name)+".idx")
}

func safeName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, string(filepath.Separator), "-")
	name = strings.ReplaceAll(name, "/", "-")
	name = strings.ReplaceAll(name, "\\", "-")
	if name == "" || name == "." || name == ".." {
		return "default"
	}
	return name
}
