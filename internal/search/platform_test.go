package search

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestPlatformFiltering(t *testing.T) {
	entries := []index.Entry{
		{Title: "echo", Description: "Common recipe", Command: "echo common", Platform: "common", Recipe: true},
		{Title: "find", Description: "Unix recipe", Command: "find unix", Platform: "unix", Recipe: true},
		{Title: "systemctl", Description: "Linux recipe", Command: "systemctl linux", Platform: "linux", Recipe: true},
		{Title: "dir", Description: "Windows recipe", Command: "dir windows", Platform: "windows", Recipe: true},
		{Title: "cp", Description: "Combined recipe", Command: "cp combined", Platform: "linux,osx", Recipe: true},
	}
	idx := &index.Index{Entries: entries}

	tests := []struct {
		platform string
		want     []string
	}{
		{"linux", []string{"echo common", "find unix", "systemctl linux", "cp combined"}},
		{"osx", []string{"echo common", "find unix", "cp combined"}},
		{"windows", []string{"echo common", "dir windows"}},
		{"common", []string{"echo common"}},
	}
	for _, tt := range tests {
		t.Run(tt.platform, func(t *testing.T) {
			s := New(idx, nil, tt.platform)
			results := s.Search("recipe", 20)
			got := make(map[string]bool, len(results))
			for _, result := range results {
				got[result.Entry.Command] = true
			}
			if len(got) != len(tt.want) {
				t.Fatalf("platform %q commands = %v, want %v", tt.platform, got, tt.want)
			}
			for _, command := range tt.want {
				if !got[command] {
					t.Errorf("platform %q commands = %v, missing %q", tt.platform, got, command)
				}
			}
		})
	}
}
