package recipes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRecipes(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadUserFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ProjectFileName)
	writeRecipes(t, path, `[
		{
			"title": "Deploy staging",
			"description": "Build and deploy the service to staging",
			"command": "make deploy ENV=staging",
			"keywords": ["deploy", "staging"]
		},
		{
			"title": "Open the service dashboard",
			"description": "Open the service dashboard in a browser",
			"command": "xdg-open https://staging.example.com",
			"platform": "linux",
			"display_server": "x11"
		}
	]`)

	entries, err := LoadUserFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(entries), 2; got != want {
		t.Fatalf("len(entries) = %d, want %d", got, want)
	}

	first := entries[0]
	if first.Title != "Deploy staging" || first.Command != "make deploy ENV=staging" {
		t.Errorf("first entry = %+v, want the deploy recipe", first)
	}
	if !first.Recipe {
		t.Error("first entry is not marked as a recipe")
	}
	if first.Platform != "common" {
		t.Errorf("first platform = %q, want common", first.Platform)
	}
	if got, want := strings.Join(first.Keywords, ","), "deploy,staging"; got != want {
		t.Errorf("first keywords = %q, want %q", got, want)
	}

	second := entries[1]
	if second.Platform != "linux" || second.DisplayServer != "x11" {
		t.Errorf("second constraints = platform %q display %q, want linux x11",
			second.Platform, second.DisplayServer)
	}
}

func TestLoadUserFileRejectsInvalidRecipes(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "missing command",
			content: `[{"title":"Deploy","description":"Deploy the service"}]`,
			want:    "missing a title, description, or command",
		},
		{
			name:    "unsupported platform",
			content: `[{"title":"Deploy","description":"Deploy the service","command":"make deploy","platform":"plan9"}]`,
			want:    "unsupported platform",
		},
		{
			name:    "unsupported shell",
			content: `[{"title":"Deploy","description":"Deploy the service","command":"make deploy","shell":"tcsh"}]`,
			want:    "unsupported shell",
		},
		{
			name:    "unsupported display",
			content: `[{"title":"Deploy","description":"Deploy the service","command":"make deploy","display_server":"console"}]`,
			want:    "unsupported display environment",
		},
		{
			name:    "unknown field",
			content: `[{"title":"Deploy","description":"Deploy the service","command":"make deploy","titel":"typo"}]`,
			want:    "unknown field",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ProjectFileName)
			writeRecipes(t, path, tt.content)
			_, err := LoadUserFile(path)
			if err == nil {
				t.Fatal("LoadUserFile() error = nil, want a validation error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("LoadUserFile() error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestFindProjectFileUsesNearestAncestor(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "parent")
	project := filepath.Join(parent, "project")
	nested := filepath.Join(project, "src", "internal")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	parentFile := filepath.Join(parent, ProjectFileName)
	projectFile := filepath.Join(project, ProjectFileName)
	writeRecipes(t, parentFile, `[]`)
	writeRecipes(t, projectFile, `[]`)

	got, err := FindProjectFile(nested)
	if err != nil {
		t.Fatal(err)
	}
	if got != projectFile {
		t.Errorf("FindProjectFile(%q) = %q, want the nearest file %q", nested, got, projectFile)
	}

	got, err = FindProjectFile(parent)
	if err != nil {
		t.Fatal(err)
	}
	if got != parentFile {
		t.Errorf("FindProjectFile(%q) = %q, want %q", parent, got, parentFile)
	}
}
