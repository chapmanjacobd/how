package search

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/golden/top_results.txt from current ranking")

const goldenTopN = 3

// TestGoldenTopResults snapshots the top results for each query in
// testdata/golden/queries.txt. A ranking change shows up as a per-query diff.
// After reviewing an intended change, run:
//
//	go test ./internal/search -run TestGoldenTopResults -update
func TestGoldenTopResults(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")

	queries := readLines(t, filepath.Join("testdata", "golden", "queries.txt"))
	got := renderTopResults(s, queries)
	snapshot := filepath.Join("testdata", "golden", "top_results.txt")

	if *updateGolden {
		if err := os.WriteFile(snapshot, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	wantBlocks := parseBlocks(readFile(t, snapshot))
	gotBlocks := parseBlocks(got)
	for _, q := range queries {
		want, ok := wantBlocks[q]
		if !ok {
			t.Errorf("%q: missing from snapshot; run with -update", q)
			continue
		}
		if diff := lineDiff(want, gotBlocks[q]); diff != "" {
			t.Errorf("%q changed:\n%s", q, diff)
		}
	}
}

func renderTopResults(s *Searcher, queries []string) string {
	var b strings.Builder
	for _, q := range queries {
		fmt.Fprintf(&b, "## %s\n", q)
		for i, r := range s.Search(q, goldenTopN) {
			fmt.Fprintf(&b, "%d. %s\n", i+1, r.Entry.Command)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// parseBlocks maps each "## query" heading to its result lines.
func parseBlocks(text string) map[string][]string {
	blocks := map[string][]string{}
	var current string
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "## "):
			current = strings.TrimPrefix(line, "## ")
			blocks[current] = []string{}
		case line != "" && current != "":
			blocks[current] = append(blocks[current], line)
		}
	}
	return blocks
}

// lineDiff reports lines removed (-) and added (+) relative to want. It is
// order-sensitive: a swap of two results shows as both lines changing.
func lineDiff(want, got []string) string {
	var b strings.Builder
	for i := range max(len(want), len(got)) {
		var w, g string
		if i < len(want) {
			w = want[i]
		}
		if i < len(got) {
			g = got[i]
		}
		if w == g {
			continue
		}
		if w != "" {
			fmt.Fprintf(&b, "- %s\n", w)
		}
		if g != "" {
			fmt.Fprintf(&b, "+ %s\n", g)
		}
	}
	return b.String()
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(readFile(t, path)))
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
