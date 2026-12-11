package gallery

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestParseEvents(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []Event
		rest string
	}{
		{"text", "ab", []Event{{Key: KeyRune, Rune: 'a'}, {Key: KeyRune, Rune: 'b'}}, ""},
		{"utf8", "é", []Event{{Key: KeyRune, Rune: 'é'}}, ""},
		{"enter carriage return", "\r", []Event{{Key: KeyEnter}}, ""},
		{"enter line feed", "\n", []Event{{Key: KeyEnter}}, ""},
		{"tab", "\t", []Event{{Key: KeyTab}}, ""},
		{"backspace", "\x7f", []Event{{Key: KeyBackspace}}, ""},
		{"escape", "\x1b", []Event{{Key: KeyEsc}}, ""},
		{"ctrl c", "\x03", []Event{{Key: KeyCtrlC}}, ""},
		{"ctrl u", "\x15", []Event{{Key: KeyCtrlU}}, ""},
		{"csi up", "\x1b[A", []Event{{Key: KeyUp}}, ""},
		{"csi down", "\x1b[B", []Event{{Key: KeyDown}}, ""},
		{"csi right with modifier", "\x1b[1;5C", []Event{{Key: KeyRight}}, ""},
		{"csi delete", "\x1b[3~", []Event{{Key: KeyDelete}}, ""},
		{"csi home", "\x1b[H", []Event{{Key: KeyHome}}, ""},
		{"csi end", "\x1b[4~", []Event{{Key: KeyEnd}}, ""},
		{"csi page up", "\x1b[5~", []Event{{Key: KeyPageUp}}, ""},
		{"csi page down", "\x1b[6~", []Event{{Key: KeyPageDown}}, ""},
		{"csi shift tab", "\x1b[Z", []Event{{Key: KeyShiftTab}}, ""},
		{"ss3 up", "\x1bOA", []Event{{Key: KeyUp}}, ""},
		{"incomplete csi", "\x1b[", nil, "\x1b["},
		{"incomplete utf8", "\xc3", nil, "\xc3"},
		{"sequence then text", "\x1b[Aj", []Event{{Key: KeyUp}, {Key: KeyRune, Rune: 'j'}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events, rest := ParseEvents([]byte(tt.data))
			if string(rest) != tt.rest {
				t.Fatalf("rest = %q, want %q", rest, tt.rest)
			}
			if len(events) != len(tt.want) {
				t.Fatalf("events = %+v, want %+v", events, tt.want)
			}
			for i := range tt.want {
				if events[i] != tt.want[i] {
					t.Errorf("event %d = %+v, want %+v", i, events[i], tt.want[i])
				}
			}
		})
	}
}

func TestFacetOfSources(t *testing.T) {
	tests := []struct {
		name  string
		entry index.Entry
		want  Facet
	}{
		{"built-in recipe", index.Entry{Recipe: true, Source: "how recipe book"}, FacetRecipes},
		{"tldr", index.Entry{Source: "tldr linux"}, FacetTLDR},
		{"tldr source url", index.Entry{Source: "https://github.com/tldr-pages/tldr/blob/main/pages/common/foo.md"}, FacetTLDR},
		{"cheat", index.Entry{Source: "cheat"}, FacetCheat},
		{"cheat source url", index.Entry{Source: "https://github.com/cheat/cheatsheets/blob/master/foo"}, FacetCheat},
		{"user", index.Entry{Source: "user recipe /home/x/.config/how/recipes.json"}, FacetUser},
		{"project", index.Entry{Project: true, Source: "project recipe /src/.how-recipes.json"}, FacetProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := facetOf(tt.entry); got != tt.want {
				t.Errorf("facetOf() = %v, want %v", got, tt.want)
			}
		})
	}
}
