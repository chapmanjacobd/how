package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestCleanKeywords(t *testing.T) {
	tests := []struct {
		name    string
		in      []string
		want    []string
		removed []string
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
			name: "whitespace is normalized",
			in:   []string{"compress   image", "image"},
			want: []string{"compress image", "image"},
		},
		{
			name: "nil input stays empty",
			in:   nil,
			want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, removed := cleanKeywords(tt.in)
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
		{Title: "find", Description: "Find files", Command: "find {{path}}", Keywords: []string{"find", "find"}},
		{Title: "find", Description: "Find files", Command: "find {{path}}", Keywords: []string{"find"}},
		{Title: "find", Description: "Find directories", Command: "find {{path}}", Keywords: []string{"find"}},
	}
	result := clean(entries)

	if got, want := len(result.entries), 2; got != want {
		t.Errorf("len(entries) = %d, want %d", got, want)
	}
	if got, want := result.duplicateEntries, 1; got != want {
		t.Errorf("duplicateEntries = %d, want %d", got, want)
	}
	if got, want := result.entries[0].Keywords, []string{"find"}; !reflect.DeepEqual(got, want) {
		t.Errorf("keywords = %q, want %q", got, want)
	}
	if got, want := result.duplicateCommands, []string{"find {{path}}"}; !reflect.DeepEqual(got, want) {
		t.Errorf("duplicateCommands = %q, want %q", got, want)
	}
}

func TestFormatRoundTrip(t *testing.T) {
	entries := []entry{
		{
			Title:         "find",
			Description:   "Find files",
			Command:       `find {{path}} -name "<pattern>"`,
			Shell:         "bash,zsh",
			DisplayServer: "x11",
			Keywords:      []string{"find", "files"},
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

func TestFormatOmitsEmptyShell(t *testing.T) {
	data := string(format([]entry{{Title: "echo", Description: "Say hi", Command: "echo hi", Keywords: []string{"echo"}}}))
	if strings.Contains(data, `"shell"`) {
		t.Errorf("format() emitted an empty shell field:\n%s", data)
	}
	if strings.Contains(data, `"display_server"`) {
		t.Errorf("format() emitted an empty display server field:\n%s", data)
	}
}
