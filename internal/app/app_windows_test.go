//go:build windows

package app

import (
	"context"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestBrowseFiltersWindowsShellCommands(t *testing.T) {
	a := newCachedApp(t, []index.Entry{
		{
			Title:    "Get-ChildItem",
			Command:  "Get-ChildItem {{path}}",
			Platform: "windows",
			Shell:    "powershell",
		},
		{
			Title:    "copy",
			Command:  "copy {{source}} {{destination}}",
			Platform: "windows",
			Shell:    "cmd",
		},
		{
			Title:    "missing",
			Command:  "missing {{path}}",
			Platform: "windows",
			Shell:    "powershell",
		},
	})

	tests := []struct {
		shell string
		want  string
	}{
		{"powershell", "Get-ChildItem {{path}}"},
		{"cmd", "copy {{source}} {{destination}}"},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			result, err := a.Browse(context.Background(), BrowseOptions{
				Platform:      "windows",
				Shell:         tt.shell,
				DisplayServer: "common",
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Entries) != 1 || result.Entries[0].Command != tt.want {
				t.Errorf("Browse(%q) = %+v, want %q", tt.shell, result.Entries, tt.want)
			}
		})
	}
}
