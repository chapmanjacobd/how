package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestCleanKeywords(t *testing.T) {
	tests := []struct {
		name        string
		title       string
		description string
		command     string
		in          []string
		want        []string
		removed     []string
	}{
		{
			name:    "duplicate tags",
			in:      []string{"pdf", "pdf"},
			want:    []string{"pdf"},
			removed: []string{"pdf"},
		},
		{
			name:    "duplicate tags are case-insensitive",
			in:      []string{"PDF", "pdf"},
			want:    []string{"PDF"},
			removed: []string{"pdf"},
		},
		{
			name:    "blank and whitespace tags are removed",
			in:      []string{"", "  ", "image"},
			want:    []string{"image"},
			removed: []string{"", ""},
		},
		{
			name:    "whitespace is normalized",
			in:      []string{"compress   image", "image"},
			want:    []string{"compress", "image"},
			removed: []string{"image"},
		},
		{
			name: "nil input stays empty",
			in:   nil,
			want: []string{},
		},
		{
			name:    "option names repeat the command",
			command: "ls --sort=size -l",
			in:      []string{"--sort=size", "-l", "size"},
			want:    []string{"size"},
			removed: []string{"--sort=size", "-l"},
		},
		{
			name:    "bare short option fragments are removed",
			command: "cp -RX {{source}} {{destination}}",
			in:      []string{"RX", "extended", "metadata"},
			want:    []string{"extended", "metadata"},
			removed: []string{"RX"},
		},
		{
			name:    "options written as name=value are removed",
			command: "git status --untracked-files=no",
			in:      []string{"untracked-files=no", "clean"},
			want:    []string{"clean"},
			removed: []string{"untracked-files=no"},
		},
		{
			name:    "possessives become their base word",
			title:   "jq",
			command: "jq . {{path}}",
			in:      []string{"jq's", "color's", "dateutils'"},
			want:    []string{"color", "dateutils"},
			removed: []string{"jq's"},
		},
		{
			name:    "a keyword that repeats the title is removed",
			title:   "docker",
			command: "docker ps",
			in:      []string{"DOCKER", "container"},
			want:    []string{"container"},
			removed: []string{"DOCKER"},
		},
		{
			name:    "a possessive of the title is removed",
			title:   "ugrep",
			command: "ugrep -e {{pattern}}",
			in:      []string{"ugrep's", "ripgrep"},
			want:    []string{"ripgrep"},
			removed: []string{"ugrep's"},
		},
		{
			name:    "punctuation-only tags are removed",
			in:      []string{"--", "??", "image"},
			want:    []string{"image"},
			removed: []string{"--", "??"},
		},
		{
			name:        "multiword keywords split and description terms removed",
			description: "Print the first ID whose boolean field is true.",
			in:          []string{"first id true boolean field", "json"},
			want:        []string{"json"},
			removed:     []string{"first", "id", "true", "boolean", "field"},
		},
		{
			name:        "keywords already in description are removed",
			description: "Search manual pages by keyword",
			in:          []string{"manual", "keyword", "apropos"},
			want:        []string{"apropos"},
			removed:     []string{"manual", "keyword"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, removed := cleanKeywords(tt.title, tt.description, tt.command, tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("cleanKeywords(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if !reflect.DeepEqual(removed, tt.removed) {
				t.Errorf("cleanKeywords(%q) removed = %q, want %q", tt.in, removed, tt.removed)
			}
		})
	}
}

func TestCleanRemovesExactDuplicateEntries(t *testing.T) {
	entries := []entry{
		{Title: "find", Description: "Find files", Command: "find {{path}}", Keywords: []string{"files", "files"}},
		{Title: "find", Description: "Find files", Command: "find {{path}}", Keywords: []string{"files"}},
		{Title: "find", Description: "Find directories", Command: "find {{path}}", Keywords: []string{"files"}},
	}
	result := clean("test.json", entries)

	if got, want := len(result.entries), 2; got != want {
		t.Errorf("len(entries) = %d, want %d", got, want)
	}
	if got, want := result.duplicateEntries, 1; got != want {
		t.Errorf("duplicateEntries = %d, want %d", got, want)
	}
	if got, want := result.entries[0].Keywords, []string{}; !reflect.DeepEqual(got, want) {
		t.Errorf("keywords = %q, want %q", got, want)
	}
	if got, want := result.duplicateCommands, []string{"find {{path}}"}; !reflect.DeepEqual(got, want) {
		t.Errorf("duplicateCommands = %q, want %q", got, want)
	}
}

func TestFormatRoundTrip(t *testing.T) {
	entries := []entry{
		{
			Title:       "find",
			Description: "Find files",
			Command:     `find {{path}} -name "<pattern>"`,
			Keywords:    []string{"find", "files"},
		},
		{
			Title:       "pdfunite",
			Description: "Merge PDFs",
			Command:     "pdfunite {{path}} {{destination}}",
			Keywords:    []string{},
		},
	}
	data := format(entries)
	got, err := decode(data)
	if err != nil {
		t.Fatalf("decode(format(entries)) error = %v\n%s", err, data)
	}
	if !reflect.DeepEqual(got, entries) {
		t.Errorf("round trip = %#v, want %#v", got, entries)
	}
}

func TestFormatOmitsEnvironmentFields(t *testing.T) {
	data := string(format([]entry{{Title: "echo", Description: "Say hi", Command: "echo hi", Keywords: []string{"echo"}}}))
	for _, field := range []string{`"platform"`, `"shell"`, `"display_server"`} {
		if strings.Contains(data, field) {
			t.Errorf("format() emitted environment field %s:\n%s", field, data)
		}
	}
}

func TestDecodeRejectsEnvironmentFieldsOnEntries(t *testing.T) {
	data := []byte(`[{"title":"find","description":"Find files","command":"find .","platform":"unix","keywords":[]}]`)
	if _, err := decode(data); err == nil {
		t.Fatal("decode() accepted a platform field in an entry")
	}
}
