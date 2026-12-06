package xdg

import (
	"path/filepath"
	"testing"
)

func TestFromEnvUsesXDGValues(t *testing.T) {
	t.Setenv("HOME", "/home/example")
	t.Setenv("XDG_CONFIG_HOME", "/config")
	t.Setenv("XDG_DATA_HOME", "/data")
	t.Setenv("XDG_CACHE_HOME", "/cache")
	t.Setenv("XDG_STATE_HOME", "/state")

	p := FromEnv()

	if p.ConfigFile() != filepath.Join("/config", "how", "config.toml") {
		t.Errorf("ConfigFile() = %q", p.ConfigFile())
	}
	if p.DataDir() != filepath.Join("/data", "how") {
		t.Errorf("DataDir() = %q", p.DataDir())
	}
	if p.CacheDir() != filepath.Join("/cache", "how") {
		t.Errorf("CacheDir() = %q", p.CacheDir())
	}
	if p.StateDir() != filepath.Join("/state", "how") {
		t.Errorf("StateDir() = %q", p.StateDir())
	}
}

func TestFromEnvFallsBackAndIgnoresRelative(t *testing.T) {
	t.Setenv("HOME", "/home/example")
	t.Setenv("XDG_CONFIG_HOME", "relative/config")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "relative/cache")
	t.Setenv("XDG_STATE_HOME", "")

	p := FromEnv()

	if p.ConfigFile() != filepath.Join("/home/example", ".config", "how", "config.toml") {
		t.Errorf("ConfigFile() = %q", p.ConfigFile())
	}
	if p.DataDir() != filepath.Join("/home/example", ".local", "share", "how") {
		t.Errorf("DataDir() = %q", p.DataDir())
	}
	if p.CacheDir() != filepath.Join("/home/example", ".cache", "how") {
		t.Errorf("CacheDir() = %q", p.CacheDir())
	}
	if p.StateDir() != filepath.Join("/home/example", ".local", "state", "how") {
		t.Errorf("StateDir() = %q", p.StateDir())
	}
}

func TestModelDirRejectsTraversal(t *testing.T) {
	p := Paths{DataHome: "/data"}
	got := p.ModelDir("../../escape")
	want := filepath.Join("/data", "how", "models", "..-..-escape")
	if got != want {
		t.Errorf("ModelDir() = %q, want %q", got, want)
	}
}
