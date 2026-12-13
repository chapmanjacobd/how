package gallery

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func testEntries() []index.Entry {
	return []index.Entry{
		{
			Title:       "git",
			Description: "Show log with graph",
			Command:     "git log --graph --oneline",
			Source:      "https://github.com/tldr-pages/tldr/blob/main/pages/common/git-log.md",
		},
		{
			Title:       "git",
			Description: "Show recent commits",
			Command:     "git log --oneline -10",
			Source:      "https://github.com/tldr-pages/tldr/blob/main/pages/common/git-log.md",
		},
		{
			Title:       "Show working tree status",
			Description: "Show working tree status",
			Command:     "git status --short",
			Source:      "user recipe /home/x/.config/how/recipes.json",
		},
		{
			Title:       "List files",
			Description: "List files",
			Command:     "ls -la",
			Platform:    "common",
			Source:      "how recipe book",
			Recipe:      true,
		},
		{
			Title:       "rg",
			Description: "Search text",
			Command:     "rg {{pattern}}",
			Platform:    "common",
			Source:      "https://github.com/cheat/cheatsheets/blob/master/rg",
			Keywords:    []string{"grep"},
		},
		{
			Title:       "rg",
			Description: "Same command as Search text",
			Command:     "rg {{pattern}}",
			Source:      "https://github.com/cheat/cheatsheets/blob/master/rg",
		},
		{
			Title:       "Deploy the service",
			Description: "Deploy the service",
			Command:     "make deploy",
			Source:      "project recipe /src/.how-recipes.json",
			Project:     true,
		},
		{
			Title:       "zip",
			Description: "Archive files",
			Command:     "zip -r {{archive}} {{path}}",
			Platform:    "linux",
			Shell:       "posix",
			Source:      "https://github.com/tldr-pages/tldr/blob/main/pages/common/zip.md",
			Keywords:    []string{"compress"},
		},
		{
			Title:       "Empty",
			Description: "No command",
			Command:     "   ",
		},
	}
}

func newTestModel(t *testing.T, opts Options) *Model {
	t.Helper()
	if opts.Width == 0 {
		opts.Width = 80
	}
	if opts.Height == 0 {
		opts.Height = 24
	}
	return New(testEntries(), opts)
}

func TestNewGroupsCommandsAndDropsDuplicates(t *testing.T) {
	m := newTestModel(t, Options{})
	if got, want := m.Total(), 7; got != want {
		t.Fatalf("Total() = %d, want %d", got, want)
	}
	if got, want := len(m.groups), 5; got != want {
		t.Fatalf("groups = %d, want %d", got, want)
	}
	if got, want := m.groups[0].name, "git"; got != want {
		t.Errorf("first group = %q, want %q", got, want)
	}
	if got, want := len(m.groups[0].entries), 3; got != want {
		t.Errorf("git entries = %d, want %d", got, want)
	}
	if got, want := len(m.rows), 8; got != want {
		t.Fatalf("rows = %d, want %d", got, want)
	}
	if m.rows[0].entry >= 0 {
		t.Errorf("rows[0] = %+v, want a group header", m.rows[0])
	}
	if m.rows[4].entry < 0 {
		t.Errorf("rows[4] = %+v, want a single-entry leaf", m.rows[4])
	}
	entry, ok := m.Selected()
	if !ok || entry.Command != "git log --graph --oneline" {
		t.Errorf("Selected() = %+v, want the first git leaf", entry)
	}
}

func TestFilterMatchesAllTermsAcrossFields(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"title and description", "list files", []string{"ls -la"}},
		{"keyword", "grep", []string{"rg {{pattern}}"}},
		{"description and keyword", "archive compress", []string{"zip -r {{archive}} {{path}}"}},
		{"command", "make deploy", []string{"make deploy"}},
		{"command family", "git", []string{"git log --graph --oneline", "git log --oneline -10", "git status --short"}},
		{"no match", "kubernetes", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t, Options{Query: tt.query})
			got := make([]string, 0, len(m.matched))
			for _, position := range m.matched {
				got = append(got, m.items[position].Command)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("matches = %v, want %v", got, tt.want)
			}
			if len(m.matched) != m.Matches() {
				t.Errorf("Matches() = %d, want %d", m.Matches(), len(m.matched))
			}
		})
	}
}

func TestFacetsFilterAndCount(t *testing.T) {
	m := newTestModel(t, Options{})
	wantCounts := map[Facet]int{
		FacetAll:     7,
		FacetRecipes: 1,
		FacetTLDR:    3,
		FacetCheat:   1,
		FacetUser:    1,
		FacetProject: 1,
	}
	for facet, want := range wantCounts {
		if got := m.facetCounts[facet]; got != want {
			t.Errorf("facet %s count = %d, want %d", facet, got, want)
		}
	}

	m.Handle(Event{Key: KeyTab})
	if got, want := m.Facet(), FacetRecipes; got != want {
		t.Fatalf("Facet() = %v, want %v", got, want)
	}
	if got, want := m.Matches(), 1; got != want {
		t.Errorf("Matches() = %d, want %d", got, want)
	}
	if entry, ok := m.Selected(); !ok || entry.Title != "List files" {
		t.Errorf("Selected() = %+v, want List files", entry)
	}

	// A group that is multiple entries wide in All becomes a single line when
	// only one entry survives the library filter.
	m.Handle(Event{Key: KeyTab}) // tldr
	if got, want := m.Matches(), 3; got != want {
		t.Errorf("tldr Matches() = %d, want %d", got, want)
	}
	if got := len(m.groups); got != 2 {
		t.Errorf("tldr groups = %d, want 2", got)
	}
}

func TestFacetCycleWraps(t *testing.T) {
	m := newTestModel(t, Options{Facet: FacetProject})
	m.Handle(Event{Key: KeyTab})
	if got, want := m.Facet(), FacetAll; got != want {
		t.Errorf("Facet() = %v, want %v", got, want)
	}
	m.Handle(Event{Key: KeyShiftTab})
	if got, want := m.Facet(), FacetProject; got != want {
		t.Errorf("Facet() after ShiftTab = %v, want %v", got, want)
	}
	if entry, ok := m.Selected(); !ok || entry.Command != "make deploy" {
		t.Errorf("Selected() = %+v, want make deploy", entry)
	}
}

func TestTreeSkipsGroupHeaders(t *testing.T) {
	m := newTestModel(t, Options{})
	if got, want := m.cursor, 1; got != want {
		t.Fatalf("initial cursor = %d, want %d (first leaf)", got, want)
	}
	m.Handle(Event{Key: KeyUp})
	if got := m.cursor; got != 1 {
		t.Errorf("cursor after Up = %d, want 1; group headers are not selectable", got)
	}
	var commands []string
	for i := 0; i < 3; i++ {
		entry, ok := m.Selected()
		if !ok {
			t.Fatalf("cursor %d is not a leaf", m.cursor)
		}
		commands = append(commands, entry.Command)
		m.Handle(Event{Key: KeyDown})
	}
	want := []string{"git log --graph --oneline", "git log --oneline -10", "git status --short"}
	if strings.Join(commands, ",") != strings.Join(want, ",") {
		t.Errorf("commands = %v, want %v", commands, want)
	}
	if entry, ok := m.Selected(); !ok || entry.Command != "ls -la" {
		t.Errorf("fourth selection = %+v, want ls -la", entry)
	}
	m.Handle(Event{Key: KeyHome})
	if entry, ok := m.Selected(); !ok || entry.Command != "git log --graph --oneline" {
		t.Errorf("Home selection = %+v, want the first leaf", entry)
	}
	m.Handle(Event{Key: KeyEnd})
	if entry, ok := m.Selected(); !ok || entry.Command != "zip -r {{archive}} {{path}}" {
		t.Errorf("End selection = %+v, want the last leaf", entry)
	}
}

func TestNavigationClampsAndScrolls(t *testing.T) {
	entries := make([]index.Entry, 30)
	for i := range entries {
		entries[i] = index.Entry{
			Title:       fmt.Sprintf("Entry %02d", i),
			Description: "command",
			Command:     fmt.Sprintf("tool %02d", i),
		}
	}
	m := New(entries, Options{Width: 60, Height: 10})
	if rows := m.pageRows(); rows != 5 {
		t.Fatalf("pageRows() = %d, want 5", rows)
	}
	if got, want := len(m.rows), 31; got != want {
		t.Fatalf("rows = %d, want %d", got, want)
	}
	for i := 0; i < 10; i++ {
		m.Handle(Event{Key: KeyDown})
	}
	entry, ok := m.Selected()
	if !ok || entry.Title != "Entry 10" {
		t.Fatalf("Selected() = %+v, want Entry 10", entry)
	}
	if m.offset == 0 {
		t.Errorf("offset = 0, want the viewport to scroll")
	}
	m.Handle(Event{Key: KeyEnd})
	entry, _ = m.Selected()
	if entry.Title != "Entry 29" {
		t.Errorf("Selected() after End = %q, want Entry 29", entry.Title)
	}
	m.Handle(Event{Key: KeyDown})
	entry, _ = m.Selected()
	if entry.Title != "Entry 29" {
		t.Errorf("Selected() past end = %q, want Entry 29", entry.Title)
	}
}

func TestHorizontalArrowsScrollSelectedCommand(t *testing.T) {
	m := newTestModel(t, Options{Width: 40, Height: 12})
	beforeCursor, beforeOffset, beforeFacet := m.cursor, m.offset, m.Facet()
	if got := m.Handle(Event{Key: KeyRight}); got != ActionNone {
		t.Errorf("Handle(Right) = %v, want ActionNone", got)
	}
	if m.listOffset == 0 {
		t.Fatal("listOffset = 0 after Right, want selected text to scroll")
	}
	if m.cursor != beforeCursor {
		t.Errorf("cursor after Right = %d, want %d", m.cursor, beforeCursor)
	}
	if m.offset != beforeOffset {
		t.Errorf("vertical offset after Right = %d, want %d", m.offset, beforeOffset)
	}
	if got := m.Facet(); got != beforeFacet {
		t.Errorf("Facet() after Right = %v, want %v", got, beforeFacet)
	}
	for i := 0; i < 100; i++ {
		m.Handle(Event{Key: KeyRight})
	}
	if got, want := m.listOffset, m.maxListOffset(); got != want {
		t.Errorf("listOffset after repeated Right = %d, want %d", got, want)
	}
	m.Handle(Event{Key: KeyLeft})
	if got, want := m.listOffset, m.maxListOffset()-1; got != want {
		t.Errorf("listOffset after Left = %d, want %d", got, want)
	}
}

func TestRandomKeySelectsAVisibleCommand(t *testing.T) {
	m := newTestModel(t, Options{Width: 40, Height: 12})
	m.randomIndex = func(n int) int { return n - 1 }
	if got := m.Handle(Event{Key: KeyRune, Rune: 'r'}); got != ActionNone {
		t.Errorf("Handle(r) = %v, want ActionNone", got)
	}
	entry, ok := m.Selected()
	if !ok {
		t.Fatal("Selected() returned no command after r")
	}
	if got, want := entry.Command, "zip -r {{archive}} {{path}}"; got != want {
		t.Errorf("Selected() after r = %q, want %q", got, want)
	}
	if m.listOffset != 0 {
		t.Errorf("listOffset after r = %d, want 0", m.listOffset)
	}
}

func TestSearchEditingAndClear(t *testing.T) {
	m := newTestModel(t, Options{})
	m.Handle(Event{Key: KeyRune, Rune: '/'})
	if !m.searching {
		t.Fatal("searching = false after /")
	}
	for _, r := range "grep" {
		m.Handle(Event{Key: KeyRune, Rune: r})
	}
	if got, want := m.Query(), "grep"; got != want {
		t.Fatalf("Query() = %q, want %q", got, want)
	}
	if got, want := m.Matches(), 1; got != want {
		t.Errorf("Matches() = %d, want %d", got, want)
	}
	m.Handle(Event{Key: KeyBackspace})
	if got, want := m.Query(), "gre"; got != want {
		t.Errorf("Query() after backspace = %q, want %q", got, want)
	}
	m.Handle(Event{Key: KeyEsc})
	if m.searching {
		t.Error("searching = true after Esc")
	}
	if got := m.Query(); got != "" {
		t.Errorf("Query() after Esc = %q, want empty", got)
	}
	if got, want := m.Matches(), m.Total(); got != want {
		t.Errorf("Matches() after clearing = %d, want %d", got, want)
	}
}

func TestHandleActions(t *testing.T) {
	tests := []struct {
		name  string
		event Event
		want  Action
	}{
		{"enter selects", Event{Key: KeyEnter}, ActionSelect},
		{"c copies", Event{Key: KeyRune, Rune: 'c'}, ActionCopy},
		{"q quits", Event{Key: KeyRune, Rune: 'q'}, ActionQuit},
		{"ctrl c quits", Event{Key: KeyCtrlC}, ActionQuit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t, Options{})
			if got := m.Handle(tt.event); got != tt.want {
				t.Errorf("Handle() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEmptyModelDoesNotSelectOrNavigate(t *testing.T) {
	m := New(nil, Options{})
	if _, ok := m.Selected(); ok {
		t.Fatal("Selected() reported an entry for an empty model")
	}
	if got := m.Handle(Event{Key: KeyEnter}); got != ActionNone {
		t.Errorf("Handle(Enter) = %v, want ActionNone", got)
	}
	if got := m.Handle(Event{Key: KeyRune, Rune: 'c'}); got != ActionNone {
		t.Errorf("Handle(c) = %v, want ActionNone", got)
	}
	m.Handle(Event{Key: KeyDown})
	if got, want := m.Status(), ""; got != want {
		t.Errorf("Status() = %q, want empty", got)
	}
}

func TestResizeRaisesMinimum(t *testing.T) {
	m := New(nil, Options{Width: 5, Height: 2})
	if m.width != minWidth || m.height != minHeight {
		t.Errorf("size = %dx%d, want %dx%d", m.width, m.height, minWidth, minHeight)
	}
}

func TestCommandNameAndSuffix(t *testing.T) {
	tests := []struct {
		command string
		name    string
		suffix  string
	}{
		{"git log --graph", "git", "log --graph"},
		{"GIT_LFS_SKIP_SMUDGE=1 git clone x", "git", "GIT_LFS_SKIP_SMUDGE=1 clone x"},
		{"ls", "ls", ""},
		{"  ", "", ""},
		{"{{command}} --flag", "{{command}}", "--flag"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if got := commandName(tt.command); got != tt.name {
				t.Errorf("commandName() = %q, want %q", got, tt.name)
			}
			if got := commandSuffix(tt.command, tt.name); got != tt.suffix {
				t.Errorf("commandSuffix() = %q, want %q", got, tt.suffix)
			}
		})
	}
}

func TestGroupNameUsesPageTitleForSnippets(t *testing.T) {
	tests := []struct {
		name  string
		entry index.Entry
		want  string
	}{
		{
			name:  "cheat page title",
			entry: index.Entry{Title: "chmod", Command: "0 - none (---)", Source: "https://github.com/cheat/cheatsheets/blob/master/chmod"},
			want:  "chmod",
		},
		{
			name:  "tldr multi-word title falls back to command",
			entry: index.Entry{Title: "git log", Command: "git log --graph", Source: "https://github.com/tldr-pages/tldr/blob/main/pages/common/git-log.md"},
			want:  "git",
		},
		{
			name:  "tldr hyphenated page title uses executable",
			entry: index.Entry{Title: "git-log", Command: "git log --graph", Source: "https://github.com/tldr-pages/tldr/blob/main/pages/common/git-log.md"},
			want:  "git",
		},
		{
			name:  "recipe uses command",
			entry: index.Entry{Title: "Deploy the service", Command: "make deploy", Recipe: true},
			want:  "make",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := groupName(tt.entry); got != tt.want {
				t.Errorf("groupName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGroupSortPutsPunctuationLast(t *testing.T) {
	entries := []index.Entry{
		{Title: "exclaim", Command: "!foo", Recipe: true},
		{Title: "dollar", Command: "$bar", Recipe: true},
		{Title: "git", Command: "git status", Recipe: true},
		{Title: "zsh", Command: "zsh -f", Recipe: true},
	}
	m := New(entries, Options{})
	names := make([]string, 0, len(m.groups))
	for _, g := range m.groups {
		names = append(names, g.name)
	}
	want := []string{"git", "zsh", "!foo", "$bar"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("group order = %v, want %v", names, want)
	}
}
