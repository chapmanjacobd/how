package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Model != "blink-8M" {
		t.Errorf("Model = %q", cfg.Model)
	}
	if cfg.Platform != "auto" {
		t.Errorf("Platform = %q", cfg.Platform)
	}
	if cfg.Results != 5 {
		t.Errorf("Results = %d", cfg.Results)
	}
}

func TestLoadOverridesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
model = "potion-retrieval-32M"
model_dir = "~/models/potion"
index = "/tmp/how.idx"
platform = "linux"
results = 3
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Model != "potion-retrieval-32M" || cfg.Platform != "linux" || cfg.Results != 3 {
		t.Errorf("Load() = %+v", cfg)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("modle = \"oops\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want unknown-key error")
	}
}

func TestApplyEnv(t *testing.T) {
	cfg := Default()
	t.Setenv("HOW_MODEL", "custom")
	t.Setenv("HOW_PLATFORM", "osx")
	t.Setenv("HOW_RESULTS", "4")

	if err := ApplyEnv(&cfg); err != nil {
		t.Fatalf("ApplyEnv() error = %v", err)
	}
	if cfg.Model != "custom" || cfg.Platform != "osx" || cfg.Results != 4 {
		t.Errorf("ApplyEnv() = %+v", cfg)
	}
}

func TestResolvePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory: %v", err)
	}

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	absolute := filepath.Join(root, "index")
	tests := []struct {
		name    string
		path    string
		dataDir string
		want    string
	}{
		{"absolute", absolute, dataDir, absolute},
		{"relative", "index/foo.idx", dataDir, filepath.Join(dataDir, "index", "foo.idx")},
		{"home", "~/foo", dataDir, filepath.Join(home, "foo")},
		{"windows home", `~\foo\bar`, dataDir, filepath.Join(home, "foo", "bar")},
		{"empty", "", dataDir, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolvePath(tt.path, tt.dataDir); got != tt.want {
				t.Errorf("ResolvePath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestValidateRejectsOutOfRangeResults(t *testing.T) {
	tests := []struct {
		results int
		ok      bool
	}{
		{0, false},
		{1, true},
		{MaxResults, true},
		{MaxResults + 1, false},
	}
	for _, tt := range tests {
		cfg := Default()
		cfg.Results = tt.results
		err := cfg.Validate()
		if (err == nil) != tt.ok {
			t.Errorf("Validate() with results=%d error = %v, want ok=%v", tt.results, err, tt.ok)
		}
	}
}

func TestValidatePlatform(t *testing.T) {
	tests := []struct {
		value string
		ok    bool
	}{
		{"auto", true},
		{"linux", true},
		{"android", true},
		{"sunos", true},
		{"plan9", false},
	}
	for _, tt := range tests {
		err := ValidatePlatform(tt.value)
		if (err == nil) != tt.ok {
			t.Errorf("ValidatePlatform(%q) error = %v, want ok=%v", tt.value, err, tt.ok)
		}
	}
}

func TestResolvePlatform(t *testing.T) {
	if got := ResolvePlatform("auto"); got != OSPlatform() {
		t.Errorf("ResolvePlatform(auto) = %q, want %q", got, OSPlatform())
	}
	if got := ResolvePlatform("osx"); got != "osx" {
		t.Errorf("ResolvePlatform(osx) = %q", got)
	}
	if runtime.GOOS == "linux" && OSPlatform() != "linux" {
		t.Errorf("OSPlatform() = %q on linux", OSPlatform())
	}
}
