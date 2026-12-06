package xdg

import (
	"path/filepath"
	"runtime"
	"testing"
)

func setHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestFromEnvUsesXDGValues(t *testing.T) {
	root := t.TempDir()
	setHome(t, root)
	config := filepath.Join(root, "config")
	data := filepath.Join(root, "data")
	cache := filepath.Join(root, "cache")
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CACHE_HOME", cache)

	p := FromEnv()

	if p.ConfigFile() != filepath.Join(config, "how", "config.toml") {
		t.Errorf("ConfigFile() = %q", p.ConfigFile())
	}
	if p.DataDir() != filepath.Join(data, "how") {
		t.Errorf("DataDir() = %q", p.DataDir())
	}
	if p.CacheDir() != filepath.Join(cache, "how") {
		t.Errorf("CacheDir() = %q", p.CacheDir())
	}
}

func TestFromEnvFallsBackAndIgnoresRelative(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "relative/config")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "relative/cache")

	configHome := filepath.Join(home, ".config")
	dataHome := filepath.Join(home, ".local", "share")
	cacheHome := filepath.Join(home, ".cache")
	if runtime.GOOS == "windows" {
		configHome = filepath.Join(home, "AppData", "Roaming")
		dataHome = filepath.Join(home, "AppData", "Local")
		cacheHome = dataHome
		t.Setenv("APPDATA", configHome)
		t.Setenv("LOCALAPPDATA", dataHome)
	}

	p := FromEnv()

	if p.ConfigFile() != filepath.Join(configHome, "how", "config.toml") {
		t.Errorf("ConfigFile() = %q", p.ConfigFile())
	}
	if p.DataDir() != filepath.Join(dataHome, "how") {
		t.Errorf("DataDir() = %q", p.DataDir())
	}
	if p.CacheDir() != filepath.Join(cacheHome, "how") {
		t.Errorf("CacheDir() = %q", p.CacheDir())
	}
}

func TestFromEnvWindowsUsesAppData(t *testing.T) {
	root := t.TempDir()
	roaming := filepath.Join(root, "roaming")
	local := filepath.Join(root, "local")
	env := map[string]string{
		"APPDATA":      roaming,
		"LOCALAPPDATA": local,
	}
	getenv := func(name string) string { return env[name] }

	p := fromEnv("windows", root, getenv)

	if p.ConfigHome != roaming {
		t.Errorf("ConfigHome = %q, want %q", p.ConfigHome, roaming)
	}
	if p.DataHome != local || p.CacheHome != local {
		t.Errorf("DataHome/CacheHome = %q/%q, want %q", p.DataHome, p.CacheHome, local)
	}
}

func TestFromEnvWindowsHonoursXDG(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "xdg-config")
	env := map[string]string{
		"APPDATA":         filepath.Join(root, "roaming"),
		"LOCALAPPDATA":    filepath.Join(root, "local"),
		"XDG_CONFIG_HOME": config,
	}
	getenv := func(name string) string { return env[name] }

	p := fromEnv("windows", root, getenv)

	if p.ConfigHome != config {
		t.Errorf("ConfigHome = %q, want %q", p.ConfigHome, config)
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
