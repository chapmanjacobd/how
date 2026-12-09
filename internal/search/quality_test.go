package search

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

func TestSearchRejectsWeakLexicalNeighbors(t *testing.T) {
	entries := []index.Entry{
		{Title: "flyctl", Description: "Create a Fly.io app", Command: "flyctl apps create {{name}}", Platform: "common"},
		{Title: "curl", Description: "Retry a failed request", Command: "curl --retry 3 {{url}}", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	for _, query := range []string{
		"how do I fly a spaceship",
		"nonsense request",
	} {
		t.Run(query, func(t *testing.T) {
			if results := s.Search(query, 1); len(results) != 0 {
				t.Errorf("Search(%q) = %+v, want no weak lexical match", query, results)
			}
		})
	}
}

func TestSearchHonorsDirectoryPreservation(t *testing.T) {
	entries := []index.Entry{
		{
			Title:       "find",
			Description: "Remove all files and directories inside a folder, keeping the folder itself",
			Command:     "find {{path}} -mindepth 1 -delete",
			Platform:    "common",
		},
		{
			Title:       "find",
			Description: "Delete files while keeping directories",
			Command:     "find {{path}} -type f -delete",
			Platform:    "common",
		},
		{
			Title:       "rm",
			Description: "Delete a directory and its contents",
			Command:     "rm -r {{path}}",
			Platform:    "common",
		},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	results := s.Search("delete files but keep directories", 1)
	if len(results) == 0 || results[0].Entry.Command != "find {{path}} -type f -delete" {
		t.Errorf("Search() = %+v, want the files-only deletion", results)
	}
}

func TestSearchPrefersTruncatingAnEmptyFile(t *testing.T) {
	entries := []index.Entry{
		{Title: "touch", Description: "Create an empty file", Command: "touch {{path}}", Platform: "common"},
		{Title: "find", Description: "Find empty files", Command: "find {{path}} -type f -empty", Platform: "common"},
		{Title: "truncate", Description: "Empty a file without deleting it", Command: "truncate -s 0 {{path}}", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	results := s.Search("empty a file", 1)
	if len(results) == 0 || results[0].Entry.Command != "truncate -s 0 {{path}}" {
		t.Errorf("Search() = %+v, want truncate", results)
	}
}

func TestSearchDefaultsArchiveExtractionToDisk(t *testing.T) {
	entries := []index.Entry{
		{Title: "tar", Description: "Extract an archive to standard output", Command: "tar xf {{path}} -O", Platform: "common"},
		{Title: "tar", Description: "Extract one file from an archive to stdout", Command: "tar -xf {{archive}} {{entry}} -O", Platform: "common"},
		{Title: "tar", Description: "Extract an archive", Command: "tar xf {{path}}", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	results := s.Search("extract an archive", 1)
	if len(results) == 0 || strings.Contains(results[0].Entry.Command, " -O") {
		t.Errorf("Search() = %+v, want extraction to disk", results)
	}

	results = s.Search("extract an archive to stdout", 1)
	if len(results) == 0 || !strings.Contains(results[0].Entry.Command, " -O") {
		t.Errorf("Search(stdout) = %+v, want extraction to stdout", results)
	}
}

func TestSearchDistinguishesDirectoryListingFromOpenFiles(t *testing.T) {
	entries := []index.Entry{
		{Title: "ls", Description: "List files in a directory", Command: "ls {{path}}", Platform: "common"},
		{Title: "lsof", Description: "List open files in a directory", Command: "lsof +D {{path}}", Platform: "common"},
		{Title: "path", Description: "Check whether a path is a directory", Command: "path is -d {{path}}", Platform: "common"},
		{Title: "ls", Description: "Show the newest entry in a directory", Command: "ls -t {{path}} | head -n 1", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	results := s.Search("show files in a directory", 1)
	if len(results) == 0 || results[0].Entry.Command != "ls {{path}}" {
		t.Errorf("Search(listing) = %+v, want directory listing", results)
	}

	results = s.Search("list open files in a directory", 1)
	if len(results) == 0 || results[0].Entry.Command != "lsof +D {{path}}" {
		t.Errorf("Search(open files) = %+v, want open-file listing", results)
	}
}

func TestSearchPreservesQuotedCommandNames(t *testing.T) {
	entries := []index.Entry{
		{Title: "git status", Description: "Show the working tree status", Command: "git status", Platform: "common"},
		{Title: "function", Description: "Run a function when a variable changes", Command: "function {{name}} --on-variable {{variable}}; {{command}}; end", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux")

	results := s.Search("how do I run 'git status'", 1)
	if len(results) == 0 || results[0].Entry.Command != "git status" {
		t.Errorf("Search() = %+v, want git status", results)
	}
}

func TestRecipesHandleQualityContrasts(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		check func(t *testing.T, result index.Entry)
	}{
		{
			query: "empty a file",
			check: func(t *testing.T, result index.Entry) {
				if !strings.HasPrefix(result.Command, "truncate ") {
					t.Errorf("command = %q, want truncate", result.Command)
				}
			},
		},
		{
			query: "extract an archive",
			check: func(t *testing.T, result index.Entry) {
				if strings.Contains(result.Command, " -O") {
					t.Errorf("command = %q, want extraction to disk", result.Command)
				}
			},
		},
		{
			query: "show files in a directory",
			check: func(t *testing.T, result index.Entry) {
				if result.Command != "ls {{path}}" {
					t.Errorf("command = %q, want directory listing", result.Command)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			tt.check(t, results[0].Entry)
		})
	}
}
