// Package xdg resolves the config, data, and cache directories used by how.
package xdg

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Paths holds the base directories for the current user.
type Paths struct {
	ConfigHome string
	DataHome   string
	CacheHome  string
}

// FromEnv resolves the base directories from the environment. XDG variables
// win when they are absolute. Windows falls back to %APPDATA% for config and
// %LOCALAPPDATA% for data and cache; other systems use the locations
// recommended by the XDG Base Directory Specification.
func FromEnv() Paths {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return fromEnv(runtime.GOOS, home, os.Getenv)
}

func fromEnv(goos, home string, getenv func(string) string) Paths {
	if goos == "windows" {
		roaming := getenv("APPDATA")
		if roaming == "" {
			roaming = filepath.Join(home, "AppData", "Roaming")
		}
		local := getenv("LOCALAPPDATA")
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		return Paths{
			ConfigHome: envPath("XDG_CONFIG_HOME", roaming, getenv),
			DataHome:   envPath("XDG_DATA_HOME", local, getenv),
			CacheHome:  envPath("XDG_CACHE_HOME", local, getenv),
		}
	}
	return Paths{
		ConfigHome: envPath("XDG_CONFIG_HOME", filepath.Join(home, ".config"), getenv),
		DataHome:   envPath("XDG_DATA_HOME", filepath.Join(home, ".local", "share"), getenv),
		CacheHome:  envPath("XDG_CACHE_HOME", filepath.Join(home, ".cache"), getenv),
	}
}

func envPath(name, fallback string, getenv func(string) string) string {
	value := getenv(name)
	if value == "" || !filepath.IsAbs(value) {
		return filepath.Clean(fallback)
	}
	return filepath.Clean(value)
}

// ConfigFile is the path of how's configuration file.
func (p Paths) ConfigFile() string {
	return filepath.Join(p.ConfigHome, "how", "config.toml")
}

// UserRecipesFile is the path of the user-wide recipe file. Project recipes
// live in a .how-recipes.json file inside the project instead.
func (p Paths) UserRecipesFile() string {
	return filepath.Join(p.ConfigHome, "how", "recipes.json")
}

// DataDir is how's data directory.
func (p Paths) DataDir() string {
	return filepath.Join(p.DataHome, "how")
}

// CacheDir is how's cache directory.
func (p Paths) CacheDir() string {
	return filepath.Join(p.CacheHome, "how")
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
