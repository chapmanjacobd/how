package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

func TestLoad(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(entries) < 100 {
		t.Errorf("len(entries) = %d, want at least 100", len(entries))
	}

	seen := make(map[string]bool)
	for _, entry := range entries {
		if !entry.Recipe {
			t.Errorf("entry %q is not marked as a recipe", entry.Title)
		}
		if !ValidPlatform(entry.Platform) {
			t.Errorf("entry %q has unsupported platform %q", entry.Title, entry.Platform)
		}
		if !ValidShell(entry.Shell) {
			t.Errorf("entry %q has unsupported shell %q", entry.Title, entry.Shell)
		}
		if !ValidDisplayServer(entry.DisplayServer) {
			t.Errorf("entry %q has unsupported display server %q", entry.Title, entry.DisplayServer)
		}
		seenKeywords := make(map[string]bool, len(entry.Keywords))
		for _, keyword := range entry.Keywords {
			if keyword == "" {
				t.Errorf("entry %q has an empty keyword", entry.Title)
				continue
			}
			if strings.Join(strings.Fields(keyword), " ") != keyword {
				t.Errorf("entry %q keyword %q has non-normalized whitespace", entry.Title, keyword)
			}
			key := strings.ToLower(keyword)
			if seenKeywords[key] {
				t.Errorf("entry %q has duplicate keyword %q", entry.Title, keyword)
			}
			seenKeywords[key] = true
		}
		seen[entry.Command] = true
	}
	if len(seen) < len(entries)-2 {
		t.Errorf("only %d unique commands for %d entries", len(seen), len(entries))
	}
}

func TestParseFilename(t *testing.T) {
	tests := []struct {
		name          string
		platform      string
		shell         string
		displayServer string
		wantErr       bool
	}{
		{name: "common.json"},
		{name: "platform-unix.json", platform: "unix"},
		{name: "shell-bash+zsh.json", shell: "bash,zsh"},
		{name: "display-x11.json", displayServer: "x11"},
		{name: "platform-unix--shell-posix.json", platform: "unix", shell: "posix"},
		{name: "platform-linux--shell-posix--display-wayland.json", platform: "linux", shell: "posix", displayServer: "wayland"},
		{name: "platform-unix--shell-bash,zsh.json", wantErr: true},
		{name: "platform-unknown.json", wantErr: true},
		{name: "shell-bash--shell-zsh.json", wantErr: true},
		{name: "unix.json", wantErr: true},
		{name: "common.json.bak", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFilename(tt.name)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseFilename(%q) error = nil, want an error", tt.name)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseFilename(%q) error = %v", tt.name, err)
			}
			want := Constraints{Platform: tt.platform, Shell: tt.shell, DisplayServer: tt.displayServer}
			if got != want {
				t.Errorf("ParseFilename(%q) = %#v, want %#v", tt.name, got, want)
			}
		})
	}
}

func TestWindowsRecipesRankShellRequests(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		shell string
		query string
		want  string
	}{
		{"powershell", "list files in a directory", "Get-ChildItem {{path}}"},
		{"powershell", "find files larger than 100mb", "Get-ChildItem {{path}} -Recurse -File | Where-Object { $_.Length -gt {{bytes}} }"},
		{"powershell", "delete a directory", "Remove-Item -Recurse -Force {{path}}"},
		{"powershell", "show running processes", "Get-Process | Sort-Object CPU -Descending | Select-Object -First 20"},
		{"powershell", "list open ports", "Get-NetTCPConnection -State Listen | Sort-Object LocalPort"},
		{"cmd", "list files in a directory", "dir {{path}}"},
		{"cmd", "find files larger than 100mb", `forfiles /P {{path}} /S /M * /C "cmd /c if @fsize GTR {{bytes}} echo @path"`},
		{"cmd", "delete a directory", "rmdir /s /q {{path}}"},
		{"cmd", "list open ports", "netstat -ano"},
	}
	for _, tt := range tests {
		t.Run(tt.shell+"/"+tt.query, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, "windows", tt.shell)
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if results[0].Entry.Command != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, results[0].Entry.Command, tt.want)
			}
		})
	}
}

func TestPowerShellRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "windows", "powershell")

	tests := []struct {
		query string
		want  string
	}{
		{"replace text in a file", "(Get-Content {{path}} -Raw) -replace"},
		{"remove blank lines from a file", "(Get-Content {{path}}) | Where-Object"},
		{"follow a log file", "Get-Content {{path}} -Tail 20 -Wait"},
		{"find files by extension", "-Filter '*.{{ext}}'"},
		{"find empty files", "Where-Object Length -eq 0"},
		{"find duplicate files", "Group-Object Hash"},
		{"show total size of a directory", "Measure-Object Length -Sum"},
		{"show disk usage by subdirectory", "[PSCustomObject]"},
		{"rename files by replacing text", "Rename-Item -NewName"},
		{"convert json to csv", "ConvertTo-Csv"},
		{"show public ip address", "api.ipify.org"},
		{"show drive letter of mounted iso", "Get-DiskImage"},
		{"show powershell version", "$PSVersionTable.PSVersion"},
		{"list local groups", "Get-LocalGroup"},
		{"list installed programs", "CurrentVersion\\Uninstall"},
		{"show windows defender status", "Get-MpComputerStatus"},
		{"list installed updates", "Get-HotFix"},
		{"show system uptime", "LastBootUpTime"},
		{"base64 encode a string", "[Convert]::ToBase64String"},
		{"map a network drive", "New-PSDrive"},
		{"generate a battery report", "powercfg /batteryreport"},
		{"list printers", "Get-Printer"},
		{"run commands in parallel", "ForEach-Object -Parallel"},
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

func TestFingerprintIsStable(t *testing.T) {
	first := Fingerprint()
	if len(first) != 16 {
		t.Fatalf("Fingerprint() = %q, want 16 hex characters", first)
	}
	if second := Fingerprint(); second != first {
		t.Errorf("Fingerprint() = %q, then %q, want a stable value", first, second)
	}
}

func TestImageRotationDirections(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	commands := make(map[string]string, len(entries))
	for _, entry := range entries {
		commands[entry.Description] = entry.Command
	}

	tests := []struct {
		description string
		want        string
	}{
		{"Rotate an image 90 degrees counterclockwise", "magick {{path}} -rotate -90 {{destination}}"},
		{"Rotate an image 90 degrees clockwise", "magick {{path}} -rotate 90 {{destination}}"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, ok := commands[tt.description]
			if !ok {
				t.Fatalf("no recipe with description %q", tt.description)
			}
			if got != tt.want {
				t.Errorf("command = %q, want %q", got, tt.want)
			}
		})
	}
}
