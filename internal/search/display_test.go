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
		{Title: "windows", Description: "Windows recipe", Command: "windows command", Platform: "common", DisplayServer: "windows", Recipe: true},
		{Title: "macos", Description: "MacOS recipe", Command: "macos command", Platform: "common", DisplayServer: "macos", Recipe: true},
		{Title: "native", Description: "Native recipe", Command: "native command", Platform: "common", DisplayServer: "windows,macos", Recipe: true},
	}
	idx := &index.Index{Entries: entries}

	tests := []struct {
		displayServer string
		want          []string
	}{
		{"x11", []string{"echo common", "x11 command", "both command"}},
		{"wayland", []string{"echo common", "wayland command", "both command"}},
		{"windows", []string{"echo common", "windows command", "native command"}},
		{"win", []string{"echo common", "windows command", "native command"}},
		{"macos", []string{"echo common", "macos command", "native command"}},
		{"osx", []string{"echo common", "macos command", "native command"}},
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
				t.Fatalf("display environment %q commands = %v, want %v", tt.displayServer, got, tt.want)
			}
			for _, command := range tt.want {
				if !got[command] {
					t.Errorf("display environment %q commands = %v, missing %q", tt.displayServer, got, command)
				}
			}
		})
	}
}
