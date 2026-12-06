package search

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestDisplayServerFiltering(t *testing.T) {
	entries := []index.Entry{
		{Title: "echo", Description: "Common recipe", Command: "echo common", Platform: "common", Recipe: true},
		{Title: "x11", Description: "X11 recipe", Command: "x11 command", Platform: "common", DisplayServer: "x11", Recipe: true},
		{Title: "wayland", Description: "Wayland recipe", Command: "wayland command", Platform: "common", DisplayServer: "wayland", Recipe: true},
		{Title: "both", Description: "Both recipe", Command: "both command", Platform: "common", DisplayServer: "x11,wayland", Recipe: true},
	}
	idx := &index.Index{Entries: entries}

	tests := []struct {
		displayServer string
		want          []string
	}{
		{"x11", []string{"echo common", "x11 command", "both command"}},
		{"wayland", []string{"echo common", "wayland command", "both command"}},
		{"common", []string{"echo common"}},
		{"", []string{"echo common"}},
	}
	for _, tt := range tests {
		t.Run(tt.displayServer, func(t *testing.T) {
			s := New(idx, nil, "linux").WithDisplayServer(tt.displayServer)
			results := s.Search("recipe", 20)
			got := make(map[string]bool, len(results))
			for _, result := range results {
				got[result.Entry.Command] = true
			}
			if len(got) != len(tt.want) {
				t.Fatalf("display server %q commands = %v, want %v", tt.displayServer, got, tt.want)
			}
			for _, command := range tt.want {
				if !got[command] {
					t.Errorf("display server %q commands = %v, missing %q", tt.displayServer, got, command)
				}
			}
		})
	}
}
