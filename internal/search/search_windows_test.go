//go:build windows

package search

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/command"
	"github.com/chapmanjacobd/how/internal/index"
)

func TestSearchPrefersInstalledPowerShellCmdlet(t *testing.T) {
	installed := command.Scan()
	if !installed.Available("Get-ChildItem") {
		t.Fatal("Scan().Available(Get-ChildItem) = false")
	}

	entries := []index.Entry{
		{
			Title:       "Get-ChildItem",
			Description: "List files in a directory",
			Command:     "Get-ChildItem {{path}}",
			Platform:    "windows",
			Shell:       "powershell",
			Recipe:      true,
		},
		{
			Title:       "missing",
			Description: "List files in a directory",
			Command:     "missing {{path}}",
			Platform:    "windows",
			Shell:       "powershell",
			Recipe:      true,
		},
	}
	results := New(&index.Index{Entries: entries}, nil, "windows", "powershell").
		WithInstalled(installed).
		Search("list files in a directory", 1)
	if len(results) != 1 || results[0].Entry.Command != "Get-ChildItem {{path}}" {
		t.Errorf("Search() = %+v, want the installed PowerShell cmdlet", results)
	}
}
