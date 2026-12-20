// Package config loads how's optional TOML configuration.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config is the user-facing configuration file.
type Config struct {
	// Model is the name of a built-in embedding model, or a custom name when
	// model_dir points at a compatible Model2Vec export.
	Model string `toml:"model"`

	// ModelDir overrides the directory holding model.safetensors,
	// tokenizer.json and config.json.
	ModelDir string `toml:"model_dir"`

	// Index overrides the compiled tldr index file.
	Index string `toml:"index"`

	// Platform selects the tldr page set: auto, common, linux, osx, windows.
	Platform string `toml:"platform"`

	// Results is the default number of commands to print.
	Results int `toml:"results"`
}

// MaxResults is the largest result count accepted from configuration or the
// command line. It keeps a mistyped -n from requesting a huge allocation.
const MaxResults = 1000

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Model:    "blink-8M",
		Platform: "auto",
		Results:  5,
	}
}

// Load reads path. A missing file is not an error; the defaults are returned.
func Load(path string) (Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}

	md, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		return cfg, fmt.Errorf("parse %s: unknown keys: %s", path, joinKeys(unknown))
	}

	if err := cfg.Validate(); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Validate checks values that the rest of the program relies on.
func (c *Config) Validate() error {
	if c.Model == "" {
		return errors.New("model must not be empty")
	}
	if c.Results < 1 {
		return errors.New("results must be at least 1")
	}
	if c.Results > MaxResults {
		return fmt.Errorf("results must be at most %d", MaxResults)
	}
	return ValidatePlatform(c.Platform)
}

// ValidatePlatform checks a tldr platform value. The empty string and auto are
// resolved to the current system before searching.
func ValidatePlatform(value string) error {
	switch value {
	case "", "auto", "common", "linux", "osx", "windows", "android", "freebsd", "netbsd", "openbsd", "sunos":
		return nil
	default:
		return fmt.Errorf("unsupported platform %q", value)
	}
}

// OSPlatform returns the tldr platform directory for the current system.
func OSPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "osx"
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	case "android":
		return "android"
	case "freebsd":
		return "freebsd"
	case "netbsd":
		return "netbsd"
	case "openbsd":
		return "openbsd"
	case "solaris", "illumos":
		return "sunos"
	default:
		return "common"
	}
}

// ResolvePlatform turns auto into a concrete tldr platform directory.
func ResolvePlatform(value string) string {
	if value == "" || value == "auto" {
		return OSPlatform()
	}
	return value
}

// ApplyEnv overlays HOW_* environment variables on cfg.
func ApplyEnv(cfg *Config) error {
	if v := os.Getenv("HOW_MODEL"); v != "" {
		cfg.Model = v
	}
	if v := os.Getenv("HOW_MODEL_DIR"); v != "" {
		cfg.ModelDir = v
	}
	if v := os.Getenv("HOW_INDEX"); v != "" {
		cfg.Index = v
	}
	if v := os.Getenv("HOW_PLATFORM"); v != "" {
		cfg.Platform = v
	}
	if v := os.Getenv("HOW_RESULTS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("HOW_RESULTS: %w", err)
		}
		cfg.Results = n
	}
	return cfg.Validate()
}

// ResolvePath resolves a config path relative to the how data directory.
// Absolute paths and home-prefixed paths are used as given.
func ResolvePath(path, dataDir string) string {
	if path == "" {
		return ""
	}
	path = expandHome(path)
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dataDir, path)
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	if strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err == nil {
			rest := strings.ReplaceAll(path[2:], `\`, string(filepath.Separator))
			return filepath.Join(home, rest)
		}
	}
	return path
}

func joinKeys(keys []toml.Key) string {
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = key.String()
	}
	return strings.Join(parts, ", ")
}
