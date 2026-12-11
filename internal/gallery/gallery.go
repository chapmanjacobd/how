// Package gallery renders an interactive, read-only browser for the local
// command reference table. It never executes a command: selecting an entry
// either prints it (the caller decides where) or copies it with OSC 52.
package gallery

import (
	"sort"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

// Facet groups reference entries by provenance. Cycling facets is the
// gallery's equivalent of a library selector.
type Facet int

const (
	FacetAll Facet = iota
	FacetRecipes
	FacetTLDR
	FacetCheat
	FacetUser
	FacetProject

	facetCount
)

var facetLabels = [...]string{
	FacetAll:     "All",
	FacetRecipes: "Recipes",
	FacetTLDR:    "tldr",
	FacetCheat:   "cheat",
	FacetUser:    "User",
	FacetProject: "Project",
}

// String returns the display label for a facet.
func (f Facet) String() string {
	if f < 0 || f >= facetCount {
		return facetLabels[FacetAll]
	}
	return facetLabels[f]
}

func facetOf(entry index.Entry) Facet {
	lowerSource := strings.ToLower(entry.Source)
	switch {
	case entry.Project || strings.HasPrefix(entry.Source, "project recipe"):
		return FacetProject
	case strings.HasPrefix(entry.Source, "user recipe"):
		return FacetUser
	case entry.Recipe:
		return FacetRecipes
	case strings.HasPrefix(lowerSource, "tldr") || strings.Contains(lowerSource, "tldr-pages/tldr"):
		return FacetTLDR
	default:
		// Pinned cheat sheets carry a github.com/cheat/cheatsheets source URL;
		// anything else is treated as cheat-sheet material rather than dropped.
		return FacetCheat
	}
}

// Options configures a gallery model.
type Options struct {
	Width       int
	Height      int
	Color       bool
	Query       string
	Facet       Facet
	Environment string
}

// Action is what a key press asks the terminal driver to do.
type Action int

const (
	ActionNone Action = iota
	ActionQuit
	ActionSelect
	ActionCopy
)

// Selection is the entry chosen when the gallery closes. OK is false when the
// user quit without choosing anything.
type Selection struct {
	Entry index.Entry
	OK    bool
}

// Model is the pure state behind the gallery view. Terminal I/O belongs to Run.
type Model struct {
	items       []index.Entry
	visible     []int
	facetCounts [facetCount]int
	query       []rune
	facet       Facet
	cursor      int
	offset      int
	width       int
	height      int
	color       bool
	searching   bool
	status      string
	environment string
}

// New builds a gallery model. Entries with no command are dropped, duplicate
// commands are collapsed, and the rest are sorted by title so browsing is
// predictable.
func New(entries []index.Entry, opts Options) *Model {
	if opts.Width <= 0 {
		opts.Width = 80
	}
	if opts.Height <= 0 {
		opts.Height = 24
	}
	m := &Model{
		facet:       opts.Facet,
		width:       opts.Width,
		height:      opts.Height,
		color:       opts.Color,
		query:       []rune(opts.Query),
		environment: opts.Environment,
	}
	if m.facet < 0 || m.facet >= facetCount {
		m.facet = FacetAll
	}
	m.Resize(m.width, m.height)
	m.items = normalizeEntries(entries)
	m.applyFilter(true)
	return m
}

func normalizeEntries(entries []index.Entry) []index.Entry {
	out := make([]index.Entry, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		command := strings.TrimSpace(entry.Command)
		if command == "" || seen[command] {
			continue
		}
		seen[command] = true
		entry.Command = command
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		left := strings.ToLower(out[i].Title)
		right := strings.ToLower(out[j].Title)
		if left != right {
			return left < right
		}
		return out[i].Command < out[j].Command
	})
	return out
}

func (m *Model) applyFilter(reset bool) {
	if reset {
		m.cursor = 0
		m.offset = 0
	}
	terms := strings.Fields(strings.ToLower(string(m.query)))
	for i := range m.facetCounts {
		m.facetCounts[i] = 0
	}
	m.visible = m.visible[:0]
	for i := range m.items {
		if !matchesTerms(m.items[i], terms) {
			continue
		}
		facet := facetOf(m.items[i])
		m.facetCounts[facet]++
		m.facetCounts[FacetAll]++
		if m.facet == FacetAll || m.facet == facet {
			m.visible = append(m.visible, i)
		}
	}
	m.clampSelection()
	m.ensureVisible()
}

func matchesTerms(entry index.Entry, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	var b strings.Builder
	b.WriteString(strings.ToLower(entry.Title))
	b.WriteByte(' ')
	b.WriteString(strings.ToLower(entry.Description))
	b.WriteByte(' ')
	b.WriteString(strings.ToLower(entry.Command))
	b.WriteByte(' ')
	b.WriteString(strings.ToLower(entry.Source))
	for _, keyword := range entry.Keywords {
		b.WriteByte(' ')
		b.WriteString(strings.ToLower(keyword))
	}
	haystack := b.String()
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m *Model) clampSelection() {
	if len(m.visible) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// Resize updates the viewport. Values below the usable minimum are raised so a
// tiny terminal still renders a coherent frame.
func (m *Model) Resize(width, height int) {
	if width < minWidth {
		width = minWidth
	}
	if height < minHeight {
		height = minHeight
	}
	m.width = width
	m.height = height
	m.ensureVisible()
}

// Query returns the current search text.
func (m *Model) Query() string { return string(m.query) }

// Facet returns the active library facet.
func (m *Model) Facet() Facet { return m.facet }

// Total returns the number of entries in the model before filtering.
func (m *Model) Total() int { return len(m.items) }

// Matches returns the number of entries visible under the current filter.
func (m *Model) Matches() int { return len(m.visible) }

// Status returns the transient status message, if any.
func (m *Model) Status() string { return m.status }

// SetStatus records a transient message shown above the help line.
func (m *Model) SetStatus(status string) { m.status = status }

// Selected returns the highlighted entry.
func (m *Model) Selected() (index.Entry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return index.Entry{}, false
	}
	return m.items[m.visible[m.cursor]], true
}

// Selection wraps Selected for the terminal driver's return value.
func (m *Model) Selection() Selection {
	entry, ok := m.Selected()
	return Selection{Entry: entry, OK: ok}
}

// Handle applies one key event and reports any request that needs I/O.
func (m *Model) Handle(event Event) Action {
	m.status = ""
	if m.searching {
		return m.handleSearch(event)
	}
	switch event.Key {
	case KeyCtrlC:
		return ActionQuit
	case KeyEsc:
		if len(m.query) > 0 {
			m.query = nil
			m.applyFilter(true)
		}
		return ActionNone
	case KeyEnter:
		if _, ok := m.Selected(); ok {
			return ActionSelect
		}
	case KeyUp:
		m.move(-1)
	case KeyDown:
		m.move(1)
	case KeyLeft:
		m.move(-m.pageRows())
	case KeyRight:
		m.move(m.pageRows())
	case KeyPageUp, KeyCtrlB, KeyCtrlU:
		m.move(-m.pageRows())
	case KeyPageDown, KeyCtrlF, KeyCtrlD:
		m.move(m.pageRows())
	case KeyHome:
		m.jump(0)
	case KeyEnd:
		m.jump(len(m.visible) - 1)
	case KeyTab:
		m.cycleFacet(1)
	case KeyShiftTab:
		m.cycleFacet(-1)
	case KeyRune:
		switch event.Rune {
		case 'q':
			return ActionQuit
		case '/':
			m.searching = true
		case 'c':
			if _, ok := m.Selected(); ok {
				return ActionCopy
			}
		case 'j':
			m.move(1)
		case 'k':
			m.move(-1)
		case 'h':
			m.move(-m.pageRows())
		case 'l':
			m.move(m.pageRows())
		case 'g':
			m.jump(0)
		case 'G':
			m.jump(len(m.visible) - 1)
		case 'f':
			m.cycleFacet(1)
		case 'F':
			m.cycleFacet(-1)
		}
	}
	return ActionNone
}

func (m *Model) handleSearch(event Event) Action {
	switch event.Key {
	case KeyEnter:
		m.searching = false
	case KeyEsc:
		m.query = nil
		m.searching = false
		m.applyFilter(true)
	case KeyBackspace:
		if len(m.query) > 0 {
			m.query = m.query[:len(m.query)-1]
			m.applyFilter(true)
		}
	case KeyCtrlU:
		m.query = nil
		m.applyFilter(true)
	case KeyUp:
		m.move(-1)
	case KeyDown:
		m.move(1)
	case KeyPageUp:
		m.move(-m.pageRows())
	case KeyPageDown:
		m.move(m.pageRows())
	case KeyRune:
		if event.Rune >= 0x20 && event.Rune != 0x7f {
			m.query = append(m.query, event.Rune)
			m.applyFilter(true)
		}
	}
	return ActionNone
}

func (m *Model) move(delta int) {
	if len(m.visible) == 0 {
		return
	}
	m.cursor += delta
	m.clampSelection()
	m.ensureVisible()
}

func (m *Model) jump(index int) {
	if len(m.visible) == 0 {
		return
	}
	m.cursor = index
	m.clampSelection()
	m.ensureVisible()
}

func (m *Model) cycleFacet(delta int) {
	m.facet = Facet((int(m.facet) + delta + int(facetCount)) % int(facetCount))
	m.applyFilter(true)
}

func (m *Model) pageRows() int {
	l := m.layout()
	rows := l.content / 2
	if rows < 1 {
		rows = 1
	}
	return rows
}

func (m *Model) ensureVisible() {
	rows := m.pageRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
	maxOffset := len(m.visible) - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
}
