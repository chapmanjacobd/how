package gallery

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestViewFillsEveryLine(t *testing.T) {
	sizes := []struct {
		width  int
		height int
	}{
		{40, 12},
		{80, 24},
		{120, 40},
		{20, 8},
	}
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			m := newTestModel(t, Options{Width: size.width, Height: size.height})
			lines := strings.Split(m.View(), "\n")
			if len(lines) != size.height {
				t.Fatalf("View() has %d lines, want %d", len(lines), size.height)
			}
			for i, line := range lines {
				if got := displayWidth(line); got != size.width {
					t.Errorf("line %d width = %d, want %d: %q", i, got, size.width, line)
				}
			}
		})
	}
}

func TestViewShowsSelectedEntryAndDetail(t *testing.T) {
	m := newTestModel(t, Options{Width: 100, Height: 24})
	view := m.View()
	for _, want := range []string{"how gallery", "▌", "git", "(3)", "Show log with graph", "git log --graph --oneline", "source:"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() does not contain %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "read-only") || strings.Contains(view, "linux/fish/common") {
		t.Errorf("View() contains unexplained environment chrome:\n%s", view)
	}
}

func TestViewUsesTreeGrouping(t *testing.T) {
	m := newTestModel(t, Options{Width: 100, Height: 24})
	view := m.View()
	if !strings.Contains(view, "  git  (3)") {
		t.Errorf("View() does not show the git group header:\n%s", view)
	}
	if !strings.Contains(view, "▌   log --graph --oneline") {
		t.Errorf("View() does not show the selected child without repeating the command name:\n%s", view)
	}
	if !strings.Contains(view, "  ls -la  List files") {
		t.Errorf("View() does not show a single-entry command on one line:\n%s", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "▌   git log") {
			t.Errorf("selected child repeats the group name: %q", line)
		}
	}
}

func TestViewUsesOffsetForScrolledRows(t *testing.T) {
	entries := make([]index.Entry, 20)
	for i := range entries {
		entries[i] = index.Entry{
			Title:       fmt.Sprintf("Entry %02d", i),
			Description: "command",
			Command:     fmt.Sprintf("cmd%02d run", i),
		}
	}
	m := New(entries, Options{Width: 60, Height: 10})
	for i := 0; i < 6; i++ {
		m.Handle(Event{Key: KeyDown})
	}

	if m.offset == 0 {
		t.Fatal("offset = 0, want a scrolled viewport")
	}
	view := m.View()
	if !strings.Contains(view, "cmd06 run") {
		t.Errorf("View() does not show the selected scrolled row:\n%s", view)
	}
	if strings.Contains(view, "cmd00 run") {
		t.Errorf("View() still shows rows before the viewport offset:\n%s", view)
	}
}

func TestViewKeepsWidthWhenListScrollsHorizontally(t *testing.T) {
	m := newTestModel(t, Options{Width: 40, Height: 12})
	for i := 0; i < 12; i++ {
		m.Handle(Event{Key: KeyRight})
	}
	for i, line := range strings.Split(m.View(), "\n") {
		if got := displayWidth(line); got != 40 {
			t.Errorf("line %d width = %d, want 40", i, got)
		}
	}
}

func TestViewShowsActiveFacetAndStatus(t *testing.T) {
	m := newTestModel(t, Options{Width: 100, Height: 24})
	if view := m.View(); !strings.Contains(view, "[All 7]") {
		t.Errorf("View() does not mark the All facet:\n%s", view)
	}
	m.Handle(Event{Key: KeyTab})
	if view := m.View(); !strings.Contains(view, "[Recipes 1]") {
		t.Errorf("View() does not mark the Recipes facet:\n%s", view)
	}
	m.SetStatus("copied command to the clipboard (OSC 52)")
	if view := m.View(); !strings.Contains(view, "copied command") {
		t.Errorf("View() does not show the status message:\n%s", view)
	}
}

func TestViewTruncatesLongTitles(t *testing.T) {
	entries := []index.Entry{{
		Title:       strings.Repeat("long title ", 30),
		Description: strings.Repeat("description ", 30),
		Command:     strings.Repeat("command ", 30),
	}}
	m := New(entries, Options{Width: 60, Height: 20})
	view := m.View()
	for i, line := range strings.Split(view, "\n") {
		if got := displayWidth(line); got != 60 {
			t.Errorf("line %d width = %d, want 60", i, got)
		}
	}
	if !strings.Contains(view, "…") {
		t.Errorf("View() does not show a truncation marker:\n%s", view)
	}
}

func TestViewHidesDetailWhenNarrow(t *testing.T) {
	m := newTestModel(t, Options{Width: 60, Height: 24})
	view := m.View()
	if strings.Contains(view, "source:") {
		t.Errorf("narrow View() shows the detail pane:\n%s", view)
	}
	for i, line := range strings.Split(view, "\n") {
		if got := displayWidth(line); got != 60 {
			t.Errorf("line %d width = %d, want 60", i, got)
		}
	}
}

func TestViewNoMatchesExplainsFilter(t *testing.T) {
	m := newTestModel(t, Options{Width: 100, Height: 24, Query: "kubernetes"})
	view := m.View()
	if !strings.Contains(view, "No commands match") {
		t.Errorf("View() does not explain an empty filter:\n%s", view)
	}
	if !strings.Contains(view, "0 of 7 commands") {
		t.Errorf("View() does not report the match count:\n%s", view)
	}
}

func TestViewWithColorStillFitsWidth(t *testing.T) {
	m := newTestModel(t, Options{Width: 100, Height: 24, Color: true})
	view := m.View()
	if !strings.Contains(view, "\x1b[") {
		t.Fatal("colored View() contains no ANSI styling")
	}
	for i, line := range strings.Split(view, "\n") {
		if got := displayWidth(line); got != 100 {
			t.Errorf("line %d width = %d, want 100", i, got)
		}
	}
}

func TestSearchPromptIsVisible(t *testing.T) {
	m := newTestModel(t, Options{Width: 100, Height: 24})
	m.Handle(Event{Key: KeyRune, Rune: '/'})
	for _, r := range "dock" {
		m.Handle(Event{Key: KeyRune, Rune: r})
	}
	view := m.View()
	if !strings.Contains(view, "search") || !strings.Contains(view, "/dock▏") {
		t.Errorf("View() does not clearly show the search prompt:\n%s", view)
	}
}

func TestViewUsesCompactNavigationChromeOnNarrowTerminals(t *testing.T) {
	m := newTestModel(t, Options{Width: 40, Height: 12})
	view := m.View()
	if !strings.Contains(view, "[All 7]") {
		t.Errorf("narrow View() does not show the active facet:\n%s", view)
	}
	if strings.Contains(view, "Recipes 1") {
		t.Errorf("narrow View() shows the full facet list:\n%s", view)
	}
	if !strings.Contains(view, "←→ scroll") {
		t.Errorf("narrow View() does not explain horizontal scrolling:\n%s", view)
	}
	if strings.Contains(view, "q qui") {
		t.Errorf("narrow View() clips the quit hint:\n%s", view)
	}
}

func TestOSC52EncodesCommand(t *testing.T) {
	sequence := OSC52("ls -la")
	if !strings.HasPrefix(sequence, "\x1b]52;c;") || !strings.HasSuffix(sequence, "\x07") {
		t.Fatalf("OSC52() = %q, want an OSC 52 clipboard sequence", sequence)
	}
	payload := strings.TrimSuffix(strings.TrimPrefix(sequence, "\x1b]52;c;"), "\x07")
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("OSC52() payload is not base64: %v", err)
	}
	if string(decoded) != "ls -la" {
		t.Errorf("OSC52() payload = %q, want %q", decoded, "ls -la")
	}
}

func TestWrapPlain(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{"words", "alpha beta gamma", 10, []string{"alpha beta", "gamma"}},
		{"hard break", "abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		{"empty", "", 10, nil},
		{"exact", "alpha", 5, []string{"alpha"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := wrapPlain(tt.text, tt.width)
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("wrapPlain() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFitPlainPadsAndTruncates(t *testing.T) {
	if got, want := fitPlain("hello", 10), "hello     "; got != want {
		t.Errorf("fitPlain() = %q, want %q", got, want)
	}
	if got, want := fitPlain("hello world", 8), "hello w…"; got != want {
		t.Errorf("fitPlain() = %q, want %q", got, want)
	}
}

func TestFitSegsPadsAndLeavesRoomForTheNextPane(t *testing.T) {
	segs := []seg{{text: "git", style: sgrBold}, {text: "  (3)"}}
	fitted := fitSegs(segs, 12)
	if got, want := displayWidth(renderSegs(fitted, 12)), 12; got != want {
		t.Errorf("fitted width = %d, want %d", got, want)
	}
	line := renderSegs(append(fitted, seg{text: "│"}), 13)
	if got := displayWidth(line); got != 13 {
		t.Errorf("composed width = %d, want 13", got)
	}
	if !strings.Contains(line, "│") {
		t.Errorf("composed line dropped the separator: %q", line)
	}
}
