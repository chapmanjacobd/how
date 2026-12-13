package gallery

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/width"
)

const (
	minWidth  = 20
	minHeight = 8
)

const (
	sgrReset   = "\x1b[0m"
	sgrBold    = "\x1b[1m"
	sgrDim     = "\x1b[2m"
	sgrReverse = "\x1b[7m"
	sgrHeader  = "\x1b[1;97;44m"
	sgrAccent  = "\x1b[36m"
	sgrWarn    = "\x1b[33m"
)

type seg struct {
	text  string
	style string
}

type layout struct {
	width       int
	height      int
	header      int
	content     int
	footer      int
	listWidth   int
	detailWidth int
	showDetail  bool
}

func (m *Model) layout() layout {
	l := layout{width: m.width, height: m.height, header: 3, footer: 2}
	l.content = l.height - l.header - l.footer
	if l.content < 1 {
		l.content = 1
	}
	if l.width >= 76 {
		l.showDetail = true
		l.listWidth = l.width * 46 / 100
		if l.listWidth < 32 {
			l.listWidth = 32
		}
		if l.listWidth > 58 {
			l.listWidth = 58
		}
		l.detailWidth = l.width - l.listWidth - 2
	} else {
		l.listWidth = l.width
	}
	return l
}

// View renders the complete frame. It returns exactly height lines, each
// padded to width, so the terminal driver can paint it without wrapping.
func (m *Model) View() string {
	l := m.layout()
	detail := m.detailSegs(l.detailWidth)
	lines := make([]string, 0, l.height)
	lines = append(lines, m.viewTitle(l))
	lines = append(lines, m.viewFacets(l))
	lines = append(lines, m.viewRule(l))
	for row := 0; row < l.content; row++ {
		lines = append(lines, m.viewContentRow(l, row, detail))
	}
	lines = append(lines, m.viewStatus(l))
	lines = append(lines, m.viewHelp(l))
	for len(lines) < l.height {
		lines = append(lines, strings.Repeat(" ", l.width))
	}
	if len(lines) > l.height {
		lines = lines[:l.height]
	}
	return strings.Join(lines, "\n")
}

func (m *Model) styled(code, text string) seg {
	if !m.color {
		code = ""
	}
	return seg{text: text, style: code}
}

func (m *Model) viewTitle(l layout) string {
	left := " how gallery "
	if m.searching {
		left = " how gallery  search "
	}
	right := m.titleRight()
	line := composeLR(left, right, l.width)
	if m.color {
		return sgrHeader + line + sgrReset
	}
	return line
}

func (m *Model) titleRight() string {
	if m.searching {
		return sanitize("/"+string(m.query)) + "▏ "
	}
	if query := m.Query(); query != "" {
		return sanitize("filter: "+query) + " · " + strconv.Itoa(len(m.matched)) + "/" + strconv.Itoa(len(m.items)) + " "
	}
	return strconv.Itoa(len(m.items)) + " commands "
}

func (m *Model) viewFacets(l layout) string {
	if l.width < 76 {
		active := "[" + facetLabels[m.facet] + " " + strconv.Itoa(m.facetCounts[m.facet]) + "]"
		return composeLR(active, "Tab libs ", l.width)
	}
	segs := make([]seg, 0, facetCount*2)
	for facet := FacetAll; facet < facetCount; facet++ {
		if len(segs) > 0 {
			segs = append(segs, seg{text: " "})
		}
		label := " " + facetLabels[facet] + " " + strconv.Itoa(m.facetCounts[facet]) + " "
		if facet == m.facet {
			label = "[" + facetLabels[facet] + " " + strconv.Itoa(m.facetCounts[facet]) + "]"
			segs = append(segs, m.styled(sgrReverse, label))
			continue
		}
		segs = append(segs, seg{text: label})
	}
	return renderSegs(segs, l.width)
}

func (m *Model) viewRule(l layout) string {
	rule := strings.Repeat("─", l.width)
	if m.color {
		return sgrDim + rule + sgrReset
	}
	return rule
}

func (m *Model) viewContentRow(l layout, row int, detail []seg) string {
	list, selected := m.listRowSegs(m.offset + row)
	list = scrollSegs(list, l.listWidth, m.listOffset)
	if selected && m.color {
		for i := range list {
			list[i].style = sgrReverse
		}
	}
	if !l.showDetail {
		return renderSegs(list, l.width)
	}
	detailText, detailStyle := "", ""
	if row < len(detail) {
		detailText = detail[row].text
		detailStyle = detail[row].style
	}
	segs := append(list, m.styled(sgrDim, "│ "))
	segs = append(segs, m.styled(detailStyle, fitPlain(detailText, l.detailWidth)))
	return renderSegs(segs, l.width)
}

// listRowSegs renders one line of the tree. Group headings carry the command
// name once; child rows show only the remaining command and the description.
func (m *Model) listRowSegs(row int) ([]seg, bool) {
	if row < 0 || row >= len(m.rows) {
		return nil, false
	}
	r := m.rows[row]
	selected := row == m.cursor
	cursor := "  "
	if selected {
		cursor = "▌ "
	}
	if r.entry < 0 {
		g := m.groups[r.group]
		return []seg{
			{text: cursor},
			m.styled(sgrBold, g.name),
			m.styled(sgrDim, "  ("+strconv.Itoa(len(g.entries))+")"),
		}, selected
	}
	entry := m.items[r.entry]
	g := m.groups[r.group]
	description := entryDescription(entry)
	if len(g.entries) > 1 {
		suffix := commandSuffix(entry.Command, g.name)
		segs := []seg{{text: cursor + "  "}}
		if suffix != "" {
			segs = append(segs, m.styled(sgrAccent, suffix), seg{text: "  "})
		}
		segs = append(segs, m.styled(sgrDim, description))
		return segs, selected
	}
	return []seg{
		{text: cursor},
		m.styled(sgrAccent, entry.Command),
		{text: "  "},
		m.styled(sgrDim, description),
	}, selected
}

func (m *Model) detailSegs(w int) []seg {
	if w <= 0 {
		return nil
	}
	entry, ok := m.Selected()
	if !ok {
		return []seg{m.styled(sgrDim, "No commands match the current filter.")}
	}
	out := make([]seg, 0, 24)
	add := func(style, text string) {
		for _, line := range wrapPlain(text, w) {
			out = append(out, m.styled(style, line))
		}
	}
	add(sgrBold, entry.Title)
	if entry.Description != "" {
		out = append(out, seg{})
		add(sgrDim, entry.Description)
	}
	out = append(out, seg{})
	for i, line := range wrapPlain(entry.Command, w-2) {
		prefix := "  "
		if i == 0 {
			prefix = "$ "
		}
		out = append(out, m.styled(sgrAccent, prefix+line))
	}
	meta := make([]string, 0, 6)
	if entry.Source != "" {
		meta = append(meta, "source: "+entry.Source)
	}
	if entry.Platform != "" && entry.Platform != "common" {
		meta = append(meta, "platform: "+entry.Platform)
	}
	if entry.Shell != "" && entry.Shell != "common" {
		meta = append(meta, "shell: "+entry.Shell)
	}
	if entry.DisplayServer != "" && entry.DisplayServer != "common" {
		meta = append(meta, "display: "+entry.DisplayServer)
	}
	if entry.Recipe {
		meta = append(meta, "recipe")
	}
	if entry.Project {
		meta = append(meta, "project recipe")
	}
	if len(meta) > 0 {
		out = append(out, seg{})
		for _, line := range meta {
			add(sgrDim, line)
		}
	}
	return out
}

func (m *Model) viewStatus(l layout) string {
	text := m.status
	if text == "" {
		text = fmt.Sprintf("%d of %d commands · %d groups · library: %s",
			len(m.matched), len(m.items), len(m.groups), m.facet)
		if query := m.Query(); query != "" {
			text += " · filter: " + query
		}
	}
	plain := fitPlain(text, l.width)
	if m.color {
		return sgrWarn + plain + sgrReset
	}
	return plain
}

func (m *Model) viewHelp(l layout) string {
	help := "↑↓ move · PgUp/PgDn page · ←→ scroll · / search · Tab library · r random · c copy · Enter select · q quit"
	if m.searching {
		help = "type to filter · Enter apply · Esc clear · Ctrl-U clear"
		if l.width < 76 {
			help = "type to filter · Enter done · Esc clear"
		}
	} else if l.width < 44 {
		help = "↑↓ / search · ←→ scroll · r · c · q"
	} else if l.width < 96 {
		help = "↑↓ / search · ←→ scroll · r random · c copy · Enter · q"
	}
	plain := fitPlain(help, l.width)
	if m.color {
		return sgrDim + plain + sgrReset
	}
	return plain
}

// OSC52 builds a terminal clipboard escape sequence. Terminals that support
// OSC 52 copy the base64 payload without how touching an external program.
func OSC52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

func composeLR(left, right string, w int) string {
	leftWidth := displayWidth(left)
	rightWidth := displayWidth(right)
	if leftWidth+rightWidth+1 <= w {
		return left + strings.Repeat(" ", w-leftWidth-rightWidth) + right
	}
	if leftWidth+1 >= w {
		return fitPlain(left, w)
	}
	return left + " " + fitPlain(right, w-leftWidth-1)
}

func renderSegs(segs []seg, w int) string {
	var b strings.Builder
	used := 0
	for _, s := range segs {
		if used >= w {
			break
		}
		text := sanitize(s.text)
		remaining := w - used
		textWidth := displayWidth(text)
		if textWidth > remaining {
			text = truncatePlain(text, remaining)
			textWidth = displayWidth(text)
		}
		if text != "" {
			if s.style != "" {
				b.WriteString(s.style)
				b.WriteString(text)
				b.WriteString(sgrReset)
			} else {
				b.WriteString(text)
			}
			used += textWidth
		}
		if textWidth > remaining || used >= w {
			break
		}
	}
	if used < w {
		b.WriteString(strings.Repeat(" ", w-used))
	}
	return b.String()
}

// fitSegs pads or truncates a segment list to exactly w cells so it can be
// composed beside another pane without the last segment swallowing the split.
func fitSegs(segs []seg, w int) []seg {
	out := make([]seg, 0, len(segs)+1)
	used := 0
	for _, s := range segs {
		if used >= w {
			break
		}
		text := sanitize(s.text)
		remaining := w - used
		if displayWidth(text) > remaining {
			text = truncatePlain(text, remaining)
		}
		if text == "" {
			continue
		}
		out = append(out, seg{text: text, style: s.style})
		used += displayWidth(text)
	}
	if used < w {
		out = append(out, seg{text: strings.Repeat(" ", w-used)})
	}
	return out
}

func scrollSegs(segs []seg, w, offset int) []seg {
	if offset <= 0 {
		return fitSegs(segs, w)
	}
	const prefixWidth = 2
	if w <= prefixWidth {
		return fitSegs(segs, w)
	}
	prefix := fitSegs(clipSegs(segs, 0, prefixWidth), prefixWidth)
	bodyWidth := w - prefixWidth
	body := fitSegs(clipSegs(segs, prefixWidth+offset, bodyWidth), bodyWidth)
	return append(prefix, body...)
}

func clipSegs(segs []seg, skip, w int) []seg {
	if w <= 0 {
		return nil
	}
	out := make([]seg, 0, len(segs))
	used := 0
	for _, s := range segs {
		text := sanitize(s.text)
		var b strings.Builder
		for _, r := range text {
			runeCells := runeWidth(r)
			if skip > 0 {
				if runeCells <= skip {
					skip -= runeCells
				} else {
					skip = 0
				}
				continue
			}
			if used+runeCells > w {
				break
			}
			b.WriteRune(r)
			used += runeCells
		}
		if b.Len() > 0 {
			out = append(out, seg{text: b.String(), style: s.style})
		}
		if used >= w {
			break
		}
	}
	return out
}

// fitPlain truncates or pads text to exactly w terminal cells.
func fitPlain(text string, w int) string {
	if w <= 0 {
		return ""
	}
	out := truncatePlain(text, w)
	used := displayWidth(out)
	if used < w {
		out += strings.Repeat(" ", w-used)
	}
	return out
}

// truncatePlain shortens text to at most w cells, appending an ellipsis when
// anything was removed.
func truncatePlain(text string, w int) string {
	if w <= 0 {
		return ""
	}
	text = sanitize(text)
	var b strings.Builder
	used := 0
	for _, r := range text {
		runeCells := runeWidth(r)
		if used+runeCells > w {
			break
		}
		b.WriteRune(r)
		used += runeCells
	}
	if used == displayWidth(text) {
		return b.String()
	}
	out := []rune(b.String())
	for used+1 > w && len(out) > 0 {
		last := out[len(out)-1]
		out = out[:len(out)-1]
		used -= runeWidth(last)
	}
	return string(out) + "…"
}

// wrapPlain greedily wraps text to w cells, hard-breaking words that are wider
// than the pane.
func wrapPlain(text string, w int) []string {
	if w <= 0 {
		return nil
	}
	words := strings.Fields(sanitize(text))
	if len(words) == 0 {
		return nil
	}
	var lines []string
	var current strings.Builder
	currentWidth := 0
	flush := func() {
		if current.Len() > 0 {
			lines = append(lines, current.String())
			current.Reset()
			currentWidth = 0
		}
	}
	for _, word := range words {
		wordWidth := displayWidth(word)
		if wordWidth > w {
			flush()
			chunks := splitWidth(word, w)
			lines = append(lines, chunks[:len(chunks)-1]...)
			current.WriteString(chunks[len(chunks)-1])
			currentWidth = displayWidth(chunks[len(chunks)-1])
			continue
		}
		needed := wordWidth
		if currentWidth > 0 {
			needed++
		}
		if currentWidth+needed > w {
			flush()
		}
		if currentWidth > 0 {
			current.WriteByte(' ')
			currentWidth++
		}
		current.WriteString(word)
		currentWidth += wordWidth
	}
	flush()
	return lines
}

func splitWidth(text string, w int) []string {
	var chunks []string
	var b strings.Builder
	used := 0
	for _, r := range text {
		runeCells := runeWidth(r)
		if used+runeCells > w && used > 0 {
			chunks = append(chunks, b.String())
			b.Reset()
			used = 0
		}
		b.WriteRune(r)
		used += runeCells
	}
	if b.Len() > 0 {
		chunks = append(chunks, b.String())
	}
	if len(chunks) == 0 {
		return []string{""}
	}
	return chunks
}

func sanitize(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, text)
}

func displayWidth(text string) int {
	text = stripANSI(text)
	total := 0
	for _, r := range text {
		total += runeWidth(r)
	}
	return total
}

func runeWidth(r rune) int {
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	default:
		return 1
	}
}

func stripANSI(text string) string {
	if !strings.ContainsRune(text, 0x1b) {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '[' {
			i += 2
			for i < len(text) && !(text[i] >= 0x40 && text[i] <= 0x7e) {
				i++
			}
			if i < len(text) {
				i++
			}
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}
