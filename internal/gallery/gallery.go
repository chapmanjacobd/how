// Package gallery renders an interactive, read-only browser for the local
// command reference table. It never executes a command: selecting an entry
// either prints it (the caller decides where) or copies it with OSC 52.
package gallery

import (
	"math/rand/v2"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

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
	Width  int
	Height int
	Color  bool
	Query  string
	Facet  Facet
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

// group collects entries that share a command name. Groups with one entry are
// rendered as a single line; larger groups get a header and indented children.
type group struct {
	name    string
	entries []int
}

// row is one rendered list line. A header row has entry < 0 and is not
// selectable.
type row struct {
	group int
	entry int
}

// Model is the pure state behind the gallery view. Terminal I/O belongs to Run.
type Model struct {
	items       []index.Entry
	matched     []int
	groups      []group
	rows        []row
	facetCounts [facetCount]int
	query       []rune
	facet       Facet
	cursor      int
	offset      int
	listOffset  int
	width       int
	height      int
	color       bool
	searching   bool
	status      string
	randomIndex func(int) int
}

// New builds a gallery model. Entries with no command are dropped, duplicate
// commands are collapsed, and the rest are grouped by command name.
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
		randomIndex: rand.IntN,
	}
	if m.facet < 0 || m.facet >= facetCount {
		m.facet = FacetAll
	}
	m.Resize(m.width, m.height)
	m.items = normalizeEntries(entries)
	m.applyFilter()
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

func (m *Model) applyFilter() {
	m.listOffset = 0
	terms := strings.Fields(strings.ToLower(string(m.query)))
	for i := range m.facetCounts {
		m.facetCounts[i] = 0
	}
	m.matched = m.matched[:0]
	for i := range m.items {
		if !matchesTerms(m.items[i], terms) {
			continue
		}
		facet := facetOf(m.items[i])
		m.facetCounts[facet]++
		m.facetCounts[FacetAll]++
		if m.facet == FacetAll || m.facet == facet {
			m.matched = append(m.matched, i)
		}
	}
	m.buildGroups()
	m.buildRows()
	if len(m.rows) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor = m.firstLeaf()
	m.offset = 0
	m.ensureVisible()
}

// buildGroups collects matching entries under their command name and sorts the
// groups alphabetically, with punctuation-only names after letters and digits.
func (m *Model) buildGroups() {
	m.groups = m.groups[:0]
	positions := make(map[string]int, len(m.matched))
	for _, itemIndex := range m.matched {
		name := groupName(m.items[itemIndex])
		key := strings.ToLower(name)
		if key == "" {
			name = "?"
			key = "?"
		}
		position, ok := positions[key]
		if !ok {
			position = len(m.groups)
			positions[key] = position
			m.groups = append(m.groups, group{name: name})
		}
		m.groups[position].entries = append(m.groups[position].entries, itemIndex)
	}
	sort.SliceStable(m.groups, func(i, j int) bool {
		left := groupSortKey(m.groups[i].name)
		right := groupSortKey(m.groups[j].name)
		if left != right {
			return left < right
		}
		return m.groups[i].name < m.groups[j].name
	})
}

func (m *Model) buildRows() {
	m.rows = m.rows[:0]
	for groupIndex := range m.groups {
		entries := m.groups[groupIndex].entries
		if len(entries) == 1 {
			m.rows = append(m.rows, row{group: groupIndex, entry: entries[0]})
			continue
		}
		m.rows = append(m.rows, row{group: groupIndex, entry: -1})
		for _, itemIndex := range entries {
			m.rows = append(m.rows, row{group: groupIndex, entry: itemIndex})
		}
	}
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

// groupName picks the heading for an entry. Cheat snippets may begin with a
// value rather than the command they invoke, so their page title is more
// reliable than the first token. tldr pages use hyphenated titles for
// subcommands such as git-log, so group them by the executable instead.
func groupName(entry index.Entry) string {
	switch facetOf(entry) {
	case FacetCheat:
		if name := index.CheatPageName(entry); name != "" {
			return name
		}
	}
	return commandName(entry.Command)
}

// commandName returns the program a command invokes, skipping a leading
// environment assignment such as GIT_LFS_SKIP_SMUDGE=1.
func commandName(command string) string {
	for _, word := range strings.Fields(command) {
		if isEnvAssignment(word) {
			continue
		}
		return word
	}
	return ""
}

// commandSuffix removes the group's command name from a command so child rows
// do not repeat the heading. Prefix environment assignments stay in place.
func commandSuffix(command, name string) string {
	if name == "" {
		return ""
	}
	fields := strings.Fields(command)
	for i, word := range fields {
		if isEnvAssignment(word) {
			continue
		}
		if !strings.EqualFold(word, name) {
			break
		}
		rest := make([]string, 0, len(fields)-1)
		rest = append(rest, fields[:i]...)
		rest = append(rest, fields[i+1:]...)
		return strings.Join(rest, " ")
	}
	return command
}

func groupSortKey(name string) string {
	if name == "" {
		return "\uffff"
	}
	r, _ := utf8.DecodeRuneInString(name)
	if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return "\uffff" + strings.ToLower(name)
	}
	return strings.ToLower(name)
}

func entryDescription(entry index.Entry) string {
	if description := strings.TrimSpace(entry.Description); description != "" {
		return description
	}
	return entry.Title
}

// isEnvAssignment reports whether word is an uppercase NAME=value token with
// an unquoted alphanumeric value. It mirrors the search package's rule so the
// gallery groups by the program that actually runs.
func isEnvAssignment(word string) bool {
	name, value, ok := strings.Cut(word, "=")
	if !ok || name == "" || value == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '_' || c >= 'A' && c <= 'Z' {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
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
	m.clampListOffset()
}

// Query returns the current search text.
func (m *Model) Query() string { return string(m.query) }

// Facet returns the active library facet.
func (m *Model) Facet() Facet { return m.facet }

// Total returns the number of entries in the model before filtering.
func (m *Model) Total() int { return len(m.items) }

// Matches returns the number of entries visible under the current filter.
func (m *Model) Matches() int { return len(m.matched) }

// Status returns the transient status message, if any.
func (m *Model) Status() string { return m.status }

// SetStatus records a transient message shown above the help line.
func (m *Model) SetStatus(status string) { m.status = status }

// Selected returns the highlighted entry. Group headers are never selectable.
func (m *Model) Selected() (index.Entry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return index.Entry{}, false
	}
	r := m.rows[m.cursor]
	if r.entry < 0 {
		return index.Entry{}, false
	}
	return m.items[r.entry], true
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
			m.applyFilter()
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
	case KeyPageUp, KeyCtrlB, KeyCtrlU:
		m.move(-m.pageRows())
	case KeyPageDown, KeyCtrlF, KeyCtrlD:
		m.move(m.pageRows())
	case KeyHome:
		m.jumpFirst()
	case KeyEnd:
		m.jumpLast()
	case KeyLeft:
		m.scrollList(-1)
	case KeyRight:
		m.scrollList(1)
	case KeyTab:
		m.cycleFacet(1)
	case KeyShiftTab:
		m.cycleFacet(-1)
	case KeyRune:
		switch event.Rune {
		case 'q':
			return ActionQuit
		case 'r':
			m.randomSelection()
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
			m.jumpFirst()
		case 'G':
			m.jumpLast()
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
		m.applyFilter()
	case KeyBackspace:
		if len(m.query) > 0 {
			m.query = m.query[:len(m.query)-1]
			m.applyFilter()
		}
	case KeyCtrlU:
		m.query = nil
		m.applyFilter()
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
			m.applyFilter()
		}
	}
	return ActionNone
}

func (m *Model) firstLeaf() int {
	for i, r := range m.rows {
		if r.entry >= 0 {
			return i
		}
	}
	return 0
}

func (m *Model) lastLeaf() int {
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i].entry >= 0 {
			return i
		}
	}
	return 0
}

func (m *Model) move(delta int) {
	if delta == 0 || len(m.rows) == 0 {
		return
	}
	step := 1
	if delta < 0 {
		step = -1
		delta = -delta
	}
	position := m.cursor
	for delta > 0 {
		next := position + step
		for next >= 0 && next < len(m.rows) && m.rows[next].entry < 0 {
			next += step
		}
		if next < 0 || next >= len(m.rows) {
			break
		}
		position = next
		delta--
	}
	if position != m.cursor {
		m.listOffset = 0
	}
	m.cursor = position
	m.ensureVisible()
}

func (m *Model) jumpFirst() {
	if len(m.rows) == 0 {
		return
	}
	m.cursor = m.firstLeaf()
	m.listOffset = 0
	m.ensureVisible()
}

func (m *Model) jumpLast() {
	if len(m.rows) == 0 {
		return
	}
	m.cursor = m.lastLeaf()
	m.listOffset = 0
	m.ensureVisible()
}

func (m *Model) randomSelection() {
	leaves := make([]int, 0, len(m.rows))
	for rowIndex, row := range m.rows {
		if row.entry >= 0 {
			leaves = append(leaves, rowIndex)
		}
	}
	if len(leaves) == 0 {
		return
	}
	randomIndex := m.randomIndex
	if randomIndex == nil {
		randomIndex = rand.IntN
	}
	m.cursor = leaves[randomIndex(len(leaves))]
	m.listOffset = 0
	m.ensureVisible()
}

func (m *Model) scrollList(delta int) {
	if delta == 0 {
		return
	}
	m.listOffset += delta
	m.clampListOffset()
}

func (m *Model) clampListOffset() {
	maxOffset := m.maxListOffset()
	if m.listOffset < 0 {
		m.listOffset = 0
	}
	if m.listOffset > maxOffset {
		m.listOffset = maxOffset
	}
}

func (m *Model) maxListOffset() int {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return 0
	}
	listWidth := m.layout().listWidth
	if listWidth <= 0 {
		return 0
	}
	segs, _ := m.listRowSegs(m.cursor)
	totalWidth := 0
	for _, s := range segs {
		totalWidth += displayWidth(s.text)
	}
	if totalWidth <= listWidth {
		return 0
	}
	return totalWidth - listWidth
}

func (m *Model) cycleFacet(delta int) {
	m.facet = Facet((int(m.facet) + delta + int(facetCount)) % int(facetCount))
	m.applyFilter()
}

func (m *Model) pageRows() int {
	l := m.layout()
	if l.content < 1 {
		return 1
	}
	return l.content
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
	maxOffset := len(m.rows) - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
}
