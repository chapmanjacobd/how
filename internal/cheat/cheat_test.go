package cheat

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const sampleSheet = `---
tags: [ docker, containers ]
---
Prose before the first description is not a command.
# To list running containers:
docker ps
docker container ls

# To run a container in the background
# and give it a name:
docker run -d <image>
    --name <name>
`

func TestParseSheet(t *testing.T) {
	entries := parseSheet("docker", sampleSheet)
	if len(entries) != 3 {
		t.Fatalf("len(entries) = %d, want 3", len(entries))
	}

	tests := []struct {
		name        string
		description string
		command     string
	}{
		{"list", "To list running containers:", "docker ps"},
		{"list alternate", "To list running containers:", "docker container ls"},
		{"named background container", "To run a container in the background and give it a name:", "docker run -d {{image}} --name {{name}}"},
	}
	for i, tt := range tests {
		entry := entries[i]
		if entry.Description != tt.description {
			t.Errorf("%s: Description = %q, want %q", tt.name, entry.Description, tt.description)
		}
		if entry.Command != tt.command {
			t.Errorf("%s: Command = %q, want %q", tt.name, entry.Command, tt.command)
		}
		if entry.Title != "docker" {
			t.Errorf("%s: Title = %q, want docker", tt.name, entry.Title)
		}
		if entry.Platform != "common" {
			t.Errorf("%s: Platform = %q, want common", tt.name, entry.Platform)
		}
		if entry.Source != "https://github.com/cheat/cheatsheets/blob/master/docker" {
			t.Errorf("%s: Source = %q", tt.name, entry.Source)
		}
		if !reflect.DeepEqual(entry.Keywords, []string{"docker", "containers"}) {
			t.Errorf("%s: Keywords = %v", tt.name, entry.Keywords)
		}
	}
}

func TestNormalizePlaceholders(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
	}{
		{"simple", "ab -n 100 <url>", "ab -n 100 {{url}}"},
		{"descriptive", "ssh <user>@<host>", "ssh {{user}}@{{host}}"},
		{"spaces", "auditctl -w <File to watch>", "auditctl -w {{File to watch}}"},
		{"input redirection", "pbcopy < file", "pbcopy < file"},
		{"output redirection", "make > out.log", "make > out.log"},
		{"redirect pair", "sort <in >out", "sort <in >out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizePlaceholders(tt.command); got != tt.want {
				t.Errorf("normalizePlaceholders(%q) = %q, want %q", tt.command, got, tt.want)
			}
		})
	}
}

func TestParseSheetIgnoresUndescribedProse(t *testing.T) {
	content := `---
tags: [ compression ]
---
7z [Args] [archive.7z]
A file archiver with the highest compression ratio

Example:
7z a archive.7z dir1
`
	if entries := parseSheet("7z", content); len(entries) != 0 {
		t.Errorf("entries = %+v, want none", entries)
	}
}

func TestParseSheetSkipsDocumentationMarkup(t *testing.T) {
	content := `# Lists
* Red
* Green

# Rules
---

# Tables
.Table title
| A | B |
`
	entries := parseSheet("asciidoctor", content)
	if len(entries) != 0 {
		t.Errorf("entries = %+v, want none", entries)
	}
}

func TestEntriesFromArchiveSkipsMetadataAndKeepsNestedSheets(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	files := []struct{ name, body string }{
		{"cheatsheets-deadbeef/docker", sampleSheet},
		{"cheatsheets-deadbeef/vim-plugins/vim-fzf", "# Pick files with fzf:\nvim $(fzf)\n"},
		{"cheatsheets-deadbeef/.github/README.md", sampleSheet},
		{"cheatsheets-deadbeef/.gitignore", sampleSheet},
	}
	for _, file := range files {
		if err := tw.WriteHeader(&tar.Header{Name: file.name, Mode: 0o644, Size: int64(len(file.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(file.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := EntriesFromArchive(&buf)
	if err != nil {
		t.Fatalf("EntriesFromArchive() error = %v", err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Title+" "+entry.Source)
	}
	want := []string{
		"docker https://github.com/cheat/cheatsheets/blob/master/docker",
		"docker https://github.com/cheat/cheatsheets/blob/master/docker",
		"docker https://github.com/cheat/cheatsheets/blob/master/docker",
		"vim-fzf https://github.com/cheat/cheatsheets/blob/master/vim-plugins/vim-fzf",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestEntriesFromDirRejectsMissingOrEmptyRoot(t *testing.T) {
	tests := []struct {
		name string
		root string
	}{
		{"missing", filepath.Join(t.TempDir(), "missing")},
		{"empty", t.TempDir()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := EntriesFromDir(tt.root)
			if err == nil {
				t.Errorf("EntriesFromDir(%q) error = nil, want an error", tt.root)
			}
			if len(entries) != 0 {
				t.Errorf("EntriesFromDir(%q) = %d entries, want none", tt.root, len(entries))
			}
		})
	}
}

func TestEntriesFromDirSkipsHiddenFiles(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(name, body string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("docker", "# List containers:\ndocker ps\n")
	mustWrite("vim-plugins/vim-fzf", "# Pick files with fzf:\nvim $(fzf)\n")
	mustWrite(".github/README.md", "# Ignored:\nnot a command\n")

	entries, err := EntriesFromDir(root)
	if err != nil {
		t.Fatalf("EntriesFromDir() error = %v", err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Title)
	}
	want := []string{"docker", "vim-fzf"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
}
