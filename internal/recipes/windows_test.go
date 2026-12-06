package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestWindowsQoLRecipeTricksRank covers the cmd upgrades and debloat registry
// edits from the Windows setup notes.
func TestWindowsQoLRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "windows", "cmd")

	tests := []struct {
		query string
		want  string
	}{
		{"install clink in cmd", "clink autorun install"},
		{"hide the clink startup logo", "clink set clink.logo none"},
		{"increase the cmd history limit", "history.max_lines"},
		{"make cmd automatically answer yes", "cmd.auto_answer answer_yes"},
		{"install a package with scoop", "scoop install {{package}}"},
		{"add the scoop extras bucket", "scoop bucket add extras"},
		{"update all scoop packages", "scoop update --all"},
		{"clean up old scoop versions", "scoop cleanup --all"},
		{"install a package with winget", "winget install --id"},
		{"add a directory to the user path permanently", "setx PATH"},
		{"find the location of an executable in cmd", "where {{command}}"},
		{"create a temporary command alias in cmd", "doskey"},
		{"restore the classic right click menu", "86ca1aa0"},
		{"disable bing search in the start menu", "AllowCloudSearch"},
		{"disable cortana", "CortanaEnabled"},
		{"disable the edge shopping assistant", "EdgeShoppingAssistantEnabled"},
		{"hide the news and weather widget", "ShellFeedsTaskbarViewMode"},
		{"hide the people button on the taskbar", "HidePeopleBar"},
		{"disable windows transparency effects", "EnableTransparency"},
		{"disable windows animations", "MinAnimate"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}

// TestPowerShellQoLRecipeTricksRank covers the PowerShell profile and module
// upgrades from the Windows setup notes.
func TestPowerShellQoLRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "windows", "powershell")

	tests := []struct {
		query string
		want  string
	}{
		{"install scoop in powershell", "get.scoop.sh"},
		{"install the everything powershell module", "Install-Module PSEverything"},
		{"install the powertab module", "Install-Module PowerTab"},
		{"use menu completion for tab in powershell", "MenuComplete"},
		{"enable zoxide directory jumping in powershell", "zoxide init powershell"},
		{"enable the starship prompt in powershell", "starship init powershell"},
		{"enable direnv in powershell", "direnv hook pwsh"},
		{"install the gnu rust toolchain on windows", "x86_64-pc-windows-gnu"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; !strings.Contains(got, tt.want) {
				t.Errorf("Search(%q) top = %q, want it to contain %q", tt.query, got, tt.want)
			}
		})
	}
}
