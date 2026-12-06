package search

import (
	"fmt"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func benchmarkEntries(count int) []index.Entry {
	entries := make([]index.Entry, count)
	for i := range entries {
		entries[i] = index.Entry{
			Title:       fmt.Sprintf("tool%d", i%50),
			Description: fmt.Sprintf("Find and process files number %d in a directory", i),
			Command:     fmt.Sprintf("tool%d --count %d {{path}}", i%50, i),
			Platform:    "common",
			Keywords:    []string{"find", "files", "directory", "process"},
		}
	}
	return entries
}

func BenchmarkNewSearcher(b *testing.B) {
	entries := benchmarkEntries(5000)
	idx := &index.Index{Entries: entries}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = New(idx, nil, "linux", "bash")
	}
}

func BenchmarkSearch(b *testing.B) {
	s := New(&index.Index{Entries: benchmarkEntries(5000)}, nil, "linux", "bash")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = s.Search("find files larger than a size", 1)
	}
}
