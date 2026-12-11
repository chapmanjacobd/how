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
			Title:       "Zeta",
			Description: "Archive files",
			Command:     "zip -r {{archive}} {{path}}",
			Platform:    "linux",
			Shell:       "posix",
			Source:      "tldr linux",
			Keywords:    []string{"compress"},
		},
		{
			Title:       "Alpha",
			Description: "List files",
			Command:     "ls -la",
			Platform:    "common",
			Source:      "how recipe book",
			Recipe:      true,
		},
		{
			Title:       "Beta",
			Description: "Search text",
			Command:     "rg {{pattern}}",
			Platform:    "common",
			Source:      "cheat",
			Keywords:    []string{"grep"},
		},
		{
			Title:       "Beta duplicate",
			Description: "Same command as Beta",
			Command:     "rg {{pattern}}",
			Source:      "cheat",
		},
		{
			Title:       "Gamma",
			Description: "Deploy the service",
			Command:     "make deploy",
			Source:      "project recipe /src/.how-recipes.json",
			Project:     true,
		},
		{
			Title:       "Delta",
			Description: "Personal shortcut",
			Command:     "echo hi",
			Source:      "user recipe /home/x/.config/how/recipes.json",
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

func TestNewSortsDropsEmptyAndDeduplicates(t *testing.T) {
	m := newTestModel(t, Options{})
	if got, want := m.Total(), 5; got != want {
		t.Fatalf("Total() = %d, want %d", got, want)
	}
	titles := make([]string, 0, m.Total())
	for _, entry := range m.items {
		titles = append(titles, entry.Title)
	}
	want := []string{"Alpha", "Beta", "Delta", "Gamma", "Zeta"}
	if strings.Join(titles, ",") != strings.Join(want, ",") {
		t.Errorf("titles = %v, want %v", titles, want)
	}
}

func TestFilterMatchesAllTermsAcrossFields(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"title", "list files", []string{"Alpha"}},
		{"keyword", "grep", []string{"Beta"}},
		{"description and keyword", "archive compress", []string{"Zeta"}},
		{"command", "make deploy", []string{"Gamma"}},
		{"source", "project recipe", []string{"Gamma"}},
		{"no match", "kubernetes", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t, Options{Query: tt.query})
			got := make([]string, 0, m.Matches())
			for _, position := range m.visible {
				got = append(got, m.items[position].Title)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("matches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFacetsFilterAndCount(t *testing.T) {
	m := newTestModel(t, Options{})
	wantCounts := map[Facet]int{
		FacetAll:     5,
		FacetRecipes: 1,
		FacetTLDR:    1,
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
	if entry, ok := m.Selected(); !ok || entry.Title != "Alpha" {
		t.Errorf("Selected() = %+v, want Alpha", entry)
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
	if rows := m.pageRows(); rows != 2 {
		t.Fatalf("pageRows() = %d, want 2", rows)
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
