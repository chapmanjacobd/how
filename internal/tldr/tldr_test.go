package tldr

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"path/filepath"
	"reflect"
	"testing"
)

const samplePage = `# tar

> Archiving utility.
> More information: <https://www.gnu.org/software/tar/>.

- [c]reate an archive and write it to a [f]ile:

` + "`tar cf {{path/to/target.tar}} {{path/to/file1 path/to/file2 ...}}`" + `

- E[x]tract a (compressed) archive [f]ile into the target directory:

` + "`tar xf {{path/to/source.tar.ext}} {{[-C|--directory]}} {{path/to/directory}}`" + `
`

func TestParsePage(t *testing.T) {
	entries := parsePage("common", "tar.md", samplePage)
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}

	first := entries[0]
	if first.Title != "tar" {
		t.Errorf("Title = %q", first.Title)
	}
	if first.Description != "create an archive and write it to a file:" {
		t.Errorf("Description = %q", first.Description)
	}
	if first.Command != "tar cf {{path/to/target.tar}} {{path/to/file1 path/to/file2 ...}}" {
		t.Errorf("Command = %q", first.Command)
	}
	if first.Platform != "common" {
		t.Errorf("Platform = %q", first.Platform)
	}
	if first.Source != "https://github.com/tldr-pages/tldr/blob/main/pages/common/tar.md" {
		t.Errorf("Source = %q", first.Source)
	}
}

func TestEntriesFromArchiveFiltersPlatforms(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{
		"tldr-deadbeef/pages/common/tar.md",
		"tldr-deadbeef/pages/linux/ls.md",
		"tldr-deadbeef/pages/osx/ls.md",
		"tldr-deadbeef/README.md",
	} {
		body := samplePage
		if name == "tldr-deadbeef/README.md" {
			body = "not a page"
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := EntriesFromArchive(&buf, []string{"common", "linux"})
	if err != nil {
		t.Fatalf("EntriesFromArchive() error = %v", err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Platform+"/"+e.Title)
	}
	want := []string{"common/tar", "common/tar", "linux/tar", "linux/tar"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestReadCommandHandlesWrappedLines(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
	}{
		{
			name: "shell continuation",
			lines: []string{
				"- example:",
				"",
				"`echo one \\",
				"two`",
			},
		},
		{
			name: "plain wrap",
			lines: []string{
				"- example:",
				"",
				"`echo one",
				"two`",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, next := readCommand(tt.lines, 1)
			if command != "echo one two" {
				t.Errorf("command = %q, want %q", command, "echo one two")
			}
			if next != 4 {
				t.Errorf("next = %d, want 4", next)
			}
		})
	}
}

func TestCleanDescription(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"[c]reate an archive and write it to a [f]ile:", "create an archive and write it to a file:"},
		{"E[x]tract a compressed archive:", "Extract a compressed archive:"},
		{"Set rights using the octal notation [OPTION]:", "Set rights using the octal notation [OPTION]:"},
	}
	for _, tt := range tests {
		if got := cleanDescription(tt.in); got != tt.want {
			t.Errorf("cleanDescription(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDisplayDescription(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		want     string
		keywords []string
	}{
		{
			name:     "file information",
			in:       "Print PDF file information:",
			want:     "Show PDF file information:",
			keywords: []string{"print"},
		},
		{
			name:     "metadata and status",
			in:       "Print PDF page count, page size, metadata, and encryption status.",
			want:     "Show PDF page count, page size, metadata, and encryption status.",
			keywords: []string{"print"},
		},
		{
			name: "actual printing",
			in:   "Print a file from the command line",
			want: "Print a file from the command line",
		},
		{
			name: "file contents",
			in:   "Print the contents of a file",
			want: "Print the contents of a file",
		},
		{
			name: "not a leading verb",
			in:   "Extract image metadata",
			want: "Extract image metadata",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, keywords := displayDescription(tt.in)
			if got != tt.want {
				t.Errorf("displayDescription(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if !reflect.DeepEqual(keywords, tt.keywords) {
				t.Errorf("displayDescription(%q) keywords = %v, want %v", tt.in, keywords, tt.keywords)
			}
		})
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
			entries, err := EntriesFromDir(tt.root, []string{"common"})
			if err == nil {
				t.Errorf("EntriesFromDir(%q) error = nil, want an error", tt.root)
			}
			if len(entries) != 0 {
				t.Errorf("EntriesFromDir(%q) = %d entries, want none", tt.root, len(entries))
			}
		})
	}
}

func TestPagePath(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		file     string
		ok       bool
	}{
		{"tldr-main/pages/common/tar.md", "common", "tar.md", true},
		{"tldr-main/pages/linux/ls.md", "linux", "ls.md", true},
		{"tldr-main/README.md", "", "", false},
		{"tldr-main/pages/common/nested/tar.md", "", "", false},
	}
	for _, tt := range tests {
		platform, file, ok := pagePath(tt.name)
		if platform != tt.platform || file != tt.file || ok != tt.ok {
			t.Errorf("pagePath(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tt.name, platform, file, ok, tt.platform, tt.file, tt.ok)
		}
	}
}
