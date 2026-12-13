package recipes

import (
	"regexp"
	"strings"
	"testing"
	"unicode"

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
			t.Errorf("entry %q has unsupported display environment %q", entry.Title, entry.DisplayServer)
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

func TestRecipeKeywordsAreAtomicAndNotInDescription(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		descriptionWords := make(map[string]bool)
		for _, word := range strings.FieldsFunc(strings.ToLower(entry.Description), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			descriptionWords[word] = true
		}
		for _, keyword := range entry.Keywords {
			if strings.ContainsAny(keyword, " \t\r\n") {
				t.Errorf("recipe %q has multiword keyword %q; use separate keywords", entry.Title, keyword)
			}
			if descriptionWords[strings.ToLower(keyword)] {
				t.Errorf("recipe %q keyword %q is already covered by its description", entry.Title, keyword)
			}
		}
	}
}

// TestPlaceholderNamesAreUniform keeps how placeholders lowercase and free of
// path or address syntax. Commands also contain native Go template actions,
// such as {{.Names}} and {{range .}}, and value alternatives, such as
// {{Inbound|Outbound}}; those are not how placeholders and are left alone.
func TestPlaceholderNamesAreUniform(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	placeholderRE := regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	for _, entry := range entries {
		for _, match := range placeholderRE.FindAllStringSubmatch(entry.Command, -1) {
			key := match[1]
			if isNativeTemplateKey(key) || strings.Contains(key, "|") {
				continue
			}
			if strings.ContainsAny(key, "ABCDEFGHIJKLMNOPQRSTUVWXYZ/\\~@:, ") {
				t.Errorf("recipe %q command %q has non-uniform placeholder %q; use a lowercase snake_case name",
					entry.Title, entry.Command, key)
			}
		}
	}
}

func isNativeTemplateKey(key string) bool {
	key = strings.TrimSpace(key)
	if strings.HasPrefix(key, ".") || strings.Contains(key, `"`) {
		return true
	}
	switch key {
	case "end", "else", "break", "continue":
		return true
	}
	for _, prefix := range []string{"range ", "if ", "with ", "define ", "template ", "block "} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// TestRecipeCommandsAreUniquePerEnvironment keeps the book free of two entries
// that provide the same command under the same platform, shell, and display
// tags. The same command may appear under different tags when the variants are
// genuinely intended for different environments.
func TestRecipeCommandsAreUniquePerEnvironment(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	type environment struct {
		platform string
		shell    string
		display  string
	}
	seen := make(map[environment]map[string]string)
	for _, entry := range entries {
		env := environment{entry.Platform, entry.Shell, entry.DisplayServer}
		if seen[env] == nil {
			seen[env] = make(map[string]string)
		}
		if previous, ok := seen[env][entry.Command]; ok {
			t.Errorf("%s: command %q is used by both %q and %q",
				Constraints{Platform: entry.Platform, Shell: entry.Shell, DisplayServer: entry.DisplayServer},
				entry.Command, previous, entry.Description)
			continue
		}
		seen[env][entry.Command] = entry.Description
	}
}

func TestLinuxRecipesDoNotUseHelpFallbacks(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	for _, entry := range entries {
		if entry.Platform == "linux" && hasHelpFlag(entry.Command) {
			t.Errorf("recipe %q uses --help fallback: %q", entry.Title, entry.Command)
		}
	}
}

func hasHelpFlag(command string) bool {
	for _, field := range strings.Fields(command) {
		if field == "--help" || strings.HasPrefix(field, "--help=") {
			return true
		}
	}
	return false
}

// TestLinuxOnlyRecipesAreLinuxPlatform keeps systemd, distro package manager,
// Linux firewall, and kernel utilities off the unix platform. "unix" includes
// macOS, where those commands do not exist.
func TestLinuxOnlyRecipesAreLinuxPlatform(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	linuxOnly := map[string]bool{
		"apt": true, "chattr": true, "dmidecode": true, "dnf": true,
		"hdparm": true, "hostnamectl": true, "inotifywait": true,
		"iptables": true, "journalctl": true, "modprobe": true,
		"mpstat": true, "nft": true, "resolvectl": true, "sar": true,
		"service": true, "snap": true, "strace": true, "systemctl": true,
		"timedatectl": true, "ufw": true, "useradd": true, "userdel": true,
		"usermod": true,
	}
	seen := make(map[string]bool, len(linuxOnly))
	for _, entry := range entries {
		if !linuxOnly[entry.Title] {
			continue
		}
		seen[entry.Title] = true
		if entry.Platform != "linux" {
			t.Errorf("recipe %q has platform %q, want linux", entry.Title, entry.Platform)
		}
	}
	for title := range linuxOnly {
		if !seen[title] {
			t.Errorf("no recipe titled %q", title)
		}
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
		{name: "display-wayland.json", displayServer: "wayland"},
		{name: "platform-unix--shell-posix.json", platform: "unix", shell: "posix"},
		{name: "platform-linux--shell-posix--display-wayland.json", platform: "linux", shell: "posix", displayServer: "wayland"},
		{name: "display-windows.json", wantErr: true},
		{name: "display-macos.json", wantErr: true},
		{name: "platform-unix--shell-bash,zsh.json", wantErr: true},
		{name: "shell-bash--platform-unix.json", wantErr: true},
		{name: "display-x11--shell-bash.json", wantErr: true},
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

func TestBashRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"replace text in a variable", "${var//"},
		{"uppercase a variable", "${var^^}"},
		{"lowercase a variable", "${var,,}"},
		{"capitalize the first letter of a variable", "${var^}"},
		{"remove prefix from variable", "${var#"},
		{"get filename from path", "${var##*/}"},
		{"remove extension from filename", "${var%.*}"},
		{"fail if variable is unset", "${var:?"},
		{"quote a string for the shell", "printf '%q"},
		{"check if string contains substring", "[[ $str == *"},
		{"extract regex capture group", "BASH_REMATCH"},
		{"split string into array", "read -ra"},
		{"append to array", "arr+=("},
		{"print array elements one per line", "${arr[@]}"},
		{"count array elements", "${#arr[@]}"},
		{"loop over associative array", "${!map[@]}"},
		{"read filenames into array", "mapfile -d ''"},
		{"read file into variable", "var=$(<"},
		{"prompt with timeout", "read -r -t"},
		{"log command output and errors", "2>&1 | tee"},
		{"log all script output", "exec > >(tee -a"},
		{"open file descriptor dynamically", "exec {fd}<"},
		{"check if tcp port is open", "/dev/tcp/"},
		{"check script syntax", "bash -n"},
		{"strict mode", "set -euo pipefail"},
		{"run command on error", "trap '{{command}}' ERR"},
		{"use aliases in script", "shopt -s expand_aliases"},
		{"append history instead of overwriting it", "shopt -s histappend"},
		{"case insensitive glob", "shopt -s nocaseglob"},
		{"change directory by typing its name", "shopt -s autocd"},
		{"last pipeline command in current shell", "shopt -s lastpipe"},
		{"ignore selected commands in history", "HISTIGNORE="},
		{"search history with up arrow", "history-search-backward"},
		{"run commands in parallel", "& wait"},
		{"run a command only if it is not already running", "pgrep -f"},
		{"retry command", "for i in {1..5}"},
		{"print unix time", "%(%s)T"},
		{"wait for file to exist", "while [[ ! -e"},
		{"get script directory", "BASH_SOURCE"},
		{"random alphanumeric string", "/dev/urandom"},
		{"check if variable is set", "[[ -v"},
		{"check if command exists", "command -v"},
		{"copy file with backup", "cp {{path}}{,.bak}"},
		{"uppercase filenames", "${f^^}"},
		{"remove comments and blank lines", "grep -vE"},
		{"print lines between patterns", "sed -n '/{{start}}"},
		{"extract urls", "https?"},
		{"url encode string", "@uri"},
		{"json array to csv", "@csv"},
		{"show lines only in second file", "comm -13"},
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

func TestPosixRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "posix")

	tests := []struct {
		query string
		want  string
	}{
		{"use a default value for an unset variable", "${var:-"},
		{"use an alternate value when a variable is set", "${var:+"},
		{"get the length of a string", "${#var}"},
		{"extract a substring from a string", "${var:"},
		{"remove the longest prefix from a variable", "${var##"},
		{"remove the longest suffix from a variable", "${var%%"},
		{"access the tenth argument", "${10}"},
		{"split a string on commas", "IFS=,"},
		{"convert a relative path to an absolute path", "$PWD/$path"},
		{"get the directory of a script", "CDPATH="},
		{"check if a command is a builtin", "command -V"},
		{"check if a variable is set even if empty", "${var+x}"},
		{"test if a string starts with a prefix", "{{prefix}}*"},
		{"test if a string ends with a suffix", "*{{suffix}}"},
		{"test if a string contains a substring", "*{{pattern}}*"},
		{"validate an integer", "*[!0-9]*"},
		{"check if stdin is a terminal", "[ -t 0 ]"},
		{"check if stdout is a terminal", "[ -t 1 ]"},
		{"check if running as root", "id -u"},
		{"check if a file is non-empty", "[ -s "},
		{"check if a path is a symlink", "[ -L "},
		{"check if a file is readable", "[ -r "},
		{"check if a file is writable", "[ -w "},
		{"check if a file is executable", "[ -x "},
		{"loop over files only if they exist", "[ -e \"$f\" ] || continue"},
		{"read a file line by line without a subshell", "done < {{path}}"},
		{"loop a fixed number of times", "i=$((i + 1))"},
		{"retry until success", "until "},
		{"check if a process is running", "kill -0"},
		{"save the pid of a background process", "pid=$!"},
		{"kill background jobs on exit", "jobs -p"},
		{"redirect a group of commands to a file", "} > {{path}}"},
		{"log all output from a script", "exec >"},
		{"print an error message to stderr", ">&2"},
		{"exit on errors and unset variables", "set -eu"},
		{"sort a file in the C locale", "LC_ALL=C sort"},
		{"pass a filename that starts with a dash", "-- {{path}}"},
		{"draw a separator line", "printf '%*s"},
		{"prompt for input in POSIX sh", "printf '{{prompt}} '; read -r"},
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

func TestFishRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "fish")

	tests := []struct {
		query string
		want  string
	}{
		{"split a string on commas", "string split"},
		{"join a list into a string", "string join"},
		{"replace all occurrences of text in a string", "string replace -a"},
		{"replace text with a regex", "string replace -r"},
		{"extract a regex capture group", "string match -rg"},
		{"test if a string matches a regex", "string match -qr"},
		{"extract a substring", "string sub -s"},
		{"escape a string for the shell", "string escape -- "},
		{"url encode a string", "string escape --style=url"},
		{"uppercase a string", "string upper"},
		{"trim whitespace from a string", "string trim"},
		{"collect multiline output into a variable", "string collect"},
		{"split nul separated output", "string split0"},
		{"print a nul separated list", "string join0"},
		{"get the basename of a path", "path basename {{path}}"},
		{"get the filename without extension", "path basename -E"},
		{"get the dirname of a path", "path dirname"},
		{"get the extension of a path", "path extension"},
		{"change the extension of a file", "path change-extension"},
		{"normalize a path", "path normalize"},
		{"resolve a path", "path resolve"},
		{"check if a path is a file", "path is -f"},
		{"check if a path is a directory", "path is -d"},
		{"filter a list to files", "path filter -f"},
		{"evaluate a math expression", "math '{{expression}}'"},
		{"round a number to the nearest integer", "math 'round("},
		{"generate a random number", "random {{start}}"},
		{"pick a random item from a list", "random choice"},
		{"get the last item in a list", "echo $list[-1]"},
		{"get a slice of a list", "echo $list["},
		{"count items in a list", "count $list"},
		{"check if a list contains an item", "contains --"},
		{"find the index of an item in a list", "contains -i"},
		{"append an item to a list", "set -a"},
		{"prepend an item to a list", "set -p"},
		{"remove an item from a list by index", "set -e {{name}}["},
		{"show variable scope", "set --show"},
		{"check if a variable is set", "set -q"},
		{"erase a variable", "set -e {{name}}"},
		{"check if a command exists", "command -sq"},
		{"list functions", "functions --names"},
		{"check if a function exists", "functions -q"},
		{"copy a function", "functions -c"},
		{"edit a function interactively", "funced"},
		{"create an alias and save it", "alias --save"},
		{"get the directory of the current script", "status dirname"},
		{"check if running in a command substitution", "status is-command-substitution"},
		{"show the exit status of the last command", "echo $status"},
		{"show the exit status of a pipeline", "echo $pipestatus"},
		{"show how long the last command took", "echo $CMD_DURATION"},
		{"loop over a list", "for x in $list"},
		{"read a file line by line", "while read -l"},
		{"loop a fixed number of times", "for i in (seq"},
		{"loop over files recursively", "**/*.{{ext}}"},
		{"use a switch statement", "switch $var"},
		{"run a command only if the previous command succeeds", "; and "},
		{"retry a command until it succeeds", "while not"},
		{"read nul separated input", "read -z"},
		{"search history with a prefix", "history search --prefix"},
		{"delete a command from history", "history delete --exact"},
		{"merge history from other sessions", "history merge"},
		{"add a command to history without running it", "history append"},
		{"create an abbreviation that expands anywhere", "abbr --add {{name}} --position anywhere"},
		{"create an abbreviation with the cursor in the middle", "--set-cursor"},
		{"bind a key to a command", "bind {{key}}"},
		{"erase a key binding", "bind --erase"},
		{"show the name of a key", "fish_key_reader"},
		{"use vi key bindings", "fish_vi_key_bindings"},
		{"add a completion for a command", "complete -c {{command}} -a"},
		{"inherit completions from another command", "complete -c {{command}} -w"},
		{"change the fish prompt theme", "fish_config prompt choose"},
		{"format a fish script", "fish_indent --write"},
		{"copy a file to the clipboard", "fish_clipboard_copy"},
		{"run fish without loading config", "fish --no-config"},
		{"profile fish startup", "fish --profile-startup"},
		{"move a directory to the front of path", "fish_add_path --move"},
		{"run a function when a variable changes", "--on-variable"},
		{"run a function on a custom event", "--on-event"},
		{"emit a custom event", "emit {{event}}"},
		{"get the current command line", "commandline"},
		{"replace the current command line", "commandline -r"},
		{"insert text at the cursor", "commandline -i"},
		{"accept the autosuggestion", "accept-autosuggestion"},
		{"set a custom prompt", "function fish_prompt"},
		{"set the window title", "function fish_title"},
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

func TestZshRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "zsh")

	tests := []struct {
		query string
		want  string
	}{
		{"lowercase a string", `${(L)var}`},
		{"quote a value for the shell", `${(q)var}`},
		{"split a string into lines", `${(f)text}`},
		{"split a command line into words", `${(z)line}`},
		{"list associative array keys", `${(k)map}`},
		{"loop over an associative array", `for k v in ${(kv)map}`},
		{"sort an array alphabetically", `${(o)arr}`},
		{"keep only array elements matching a pattern", `${(M)arr:#`},
		{"replace text in every array element", `${arr//`},
		{"convert a path to an absolute path", `${var:a}`},
		{"count the elements in an array", `${#arr}`},
		{"get the last element of an array", `$arr[-1]`},
		{"get a slice of an array", `$arr[`},
		{"append an item to an array", `arr+=(`},
		{"remove an array element by index", `arr[{{index}}]=()`},
		{"check if an array contains an element", `arr[(I)`},
		{"check if a variable is set", `${+var}`},
		{"check if a command exists", `${+commands`},
		{"list all shell functions", `${(k)functions}`},
		{"show a function definition", `functions {{name}}`},
		{"show the function call stack", `$funcstack`},
		{"print command history without line numbers", `fc -ln`},
		{"show the exit status of each command in a pipeline", `$pipestatus`},
		{"extract a regex capture group", `$match[1]`},
		{"use pcre in a regex match", `rematch_pcre`},

		{"prompt for input in zsh", `?{{prompt}}`},
		{"ask a yes or no question", `read -q`},
		{"read a single keypress", `read -k 1`},
		{"read a password without echoing", `read -s`},
		{"read words into an array", `read -A`},
		{"read input with a timeout", `read -t`},
		{"read input until a delimiter", `read -d`},
		{"edit a variable interactively", `vared`},

		{"print text without interpreting backslashes", `print -r`},
		{"print colored text", `%F{red}`},
		{"add a command to history without running it", `print -s`},
		{"store formatted output in a variable", `print -v`},
		{"expand prompt escapes in a string", `print -P '{{format}}'`},

		{"enable extended zsh glob operators", `setopt extended_glob`},
		{"match globs case-insensitively", `unsetopt case_glob`},
		{"include dotfiles in glob expansion", `setopt glob_dots`},
		{"remove unmatched globs instead of failing", `setopt null_glob`},
		{"list symbolic links", `*(@)`},
		{"list executable files", `*(*)`},
		{"list files including dotfiles", `*(D)`},
		{"show the three largest files", `(.OL[1,3])`},
		{"list files not ending in an extension", `*~*.`},

		{"prevent redirection from overwriting files", `setopt no_clobber`},
		{"change directory by typing its name", `setopt auto_cd`},
		{"share history between zsh sessions", `setopt share_history`},
		{"omit commands that start with a space from history", `setopt hist_ignore_space`},
		{"ignore duplicate commands in history", `setopt hist_ignore_dups`},
		{"add timestamps to history entries", `setopt extended_history`},
		{"make a pipeline fail when any command fails", `setopt pipe_fail`},
		{"free ctrl-s and ctrl-q from terminal flow control", `unsetopt flow_control`},
		{"cycle through completion candidates", `setopt menu_complete`},
		{"correct misspelled commands automatically", `setopt correct`},
		{"enable variables in the prompt", `setopt prompt_subst`},

		{"add a directory to path", `path+=({{path}})`},
		{"remove duplicate entries from path", `path=(${(u)path})`},
		{"create a named directory", `hash -d`},
		{"change to a named directory", `cd ~{{name}}`},

		{"initialize zsh completions quickly", `compinit -C`},
		{"assign a completion function to a command", `compdef _`},
		{"use generic gnu completion", `_gnu_generic`},
		{"make completion case-insensitive", `matcher-list`},
		{"select completions from a menu", `menu select`},
		{"color completion listings", `list-colors`},
		{"add spelling correction to completion", `completer`},

		{"remove a key binding", `bindkey -r`},
		{"bind a key in a specific keymap", `bindkey -M`},
		{"display a message below the command line", `zle -M`},

		{"run a function before each prompt", `add-zsh-hook precmd`},
		{"run a function after changing directories", `add-zsh-hook chpwd`},
		{"run a function before executing a command", `add-zsh-hook preexec`},
		{"remove a function from a hook", `add-zsh-hook -d`},

		{"print the current epoch time", `$EPOCHSECONDS`},
		{"measure how long a command takes", `EPOCHREALTIME - start`},
		{"format a date with strftime", `strftime`},
		{"read a file into a variable without a subshell", `$mapfile[`},
		{"calculate a square root", `sqrt(`},
		{"run a command on each glob match", `zargs --`},
		{"run a command on files in parallel", `zargs -P`},
		{"rename files with a wildcard pattern", `zmv -W`},
		{"evaluate a math expression with zcalc", `zcalc -e`},

		{"show the current directory in the prompt", `PROMPT='%~`},
		{"color the current directory in the prompt", `%F{green}`},
		{"show the last command's exit status in the prompt", `PROMPT='%?`},
		{"show the current git branch in the prompt", `git branch --show-current`},

		{"create a global alias", `alias -g`},
		{"open files by extension with a suffix alias", `alias -s`},
		{"write output to two files", `> {{path}} > {{destination}}`},
		{"expand a command name to its full path", `={{command}}`},
		{"convert a number to hexadecimal", `[##16]`},
		{"pad a number with leading zeros", `${(l:{{width}}::0:)`},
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

func TestNushellRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "nushell")

	tests := []struct {
		query string
		want  string
	}{
		{"run a nushell command from another shell", "nu -c"},
		{"check a nushell script for syntax errors", "nu-check {{path}}"},
		{"measure how long a nushell command takes", "timeit"},
		{"show the type and structure of a nushell value", "describe --detailed"},
		{"convert text to uppercase in nushell", "str upcase"},
		{"convert text to lowercase in nushell", "str downcase"},
		{"capitalize the first letter of text in nushell", "str capitalize"},
		{"convert text to title case in nushell", "str title-case"},
		{"convert text to camel case in nushell", "str camel-case"},
		{"convert text to kebab case in nushell", "str kebab-case"},
		{"convert text to snake case in nushell", "str snake-case"},
		{"replace all occurrences of text in nushell", "str replace --all"},
		{"replace text with a regular expression in nushell", "str replace --regex"},
		{"check whether text contains a substring in nushell", "str contains"},
		{"check whether text starts with a prefix in nushell", "str starts-with"},
		{"check whether text ends with a suffix in nushell", "str ends-with"},
		{"split a string into rows on a delimiter in nushell", "split row"},
		{"split a string into columns on a delimiter in nushell", "split column"},
		{"split text into words in nushell", "split words"},
		{"split text into characters in nushell", "split chars"},
		{"extract named fields from text with a pattern in nushell", "parse '{{pattern}}'"},
		{"extract fields with a regular expression in nushell", "parse --regex"},
		{"extract a substring by character range in nushell", "str substring"},
		{"find the position of a substring in nushell", "str index-of"},
		{"trim whitespace from text in nushell", "str trim"},
		{"count the characters in a string in nushell", "str length"},
		{"reverse a string in nushell", "str reverse"},
		{"join a list into a string with a delimiter in nushell", "str join"},
		{"expand brace alternatives into a list in nushell", "str expand"},
		{"count words, lines, and bytes in text in nushell", "str stats"},
		{"remove ANSI color codes from text in nushell", "ansi strip"},
		{"interpolate a value into a string in nushell", "$'"},
		{"create a table from inline rows in nushell", "[[{{columns}}]"},
		{"filter rows by a condition in nushell", "where"},
		{"select columns from a table in nushell", "select {{columns}}"},
		{"remove columns from a table in nushell", "reject"},
		{"rename columns in a table in nushell", "rename"},
		{"add a column to a table in nushell", "insert"},
		{"update a column in a table in nushell", "update"},
		{"add or update a column in a table in nushell", "upsert"},
		{"move a column before another column in nushell", "move"},
		{"merge two records in nushell", "merge"},
		{"sort rows by a column in nushell", "sort-by"},
		{"sort rows by a column in reverse order in nushell", "--reverse"},
		{"sort alphanumeric values naturally in nushell", "--natural"},
		{"remove duplicate rows in nushell", "uniq"},
		{"count occurrences of each list value in nushell", "uniq --count"},
		{"count unique values in a table column in nushell", "uniq-by"},
		{"group table rows by a column in nushell", "group-by"},
		{"show a histogram of a table column in nushell", "histogram"},
		{"run an expression on every row in nushell", "each"},
		{"transform rows in parallel in nushell", "par-each"},
		{"reduce a list to one value in nushell", "reduce"},
		{"add row indexes to a list in nushell", "enumerate"},
		{"combine two lists into pairs in nushell", "zip"},
		{"flatten nested lists in nushell", "flatten"},
		{"remove null values from a list in nushell", "compact"},
		{"fill missing values in a table column in nushell", "default"},
		{"take the first rows of a table in nushell", "first"},
		{"take the last rows of a table in nushell", "last"},
		{"skip the first rows of a table in nushell", "skip"},
		{"drop a row by index in nushell", "drop nth"},
		{"split rows into fixed-size chunks in nushell", "chunks"},
		{"create a sliding window over a list in nushell", "window"},
		{"take every nth row in nushell", "every"},
		{"count the rows in a table in nushell", "length"},
		{"check whether a table or list is empty in nushell", "is-empty"},
		{"show all table columns without truncation in nushell", "table --expand"},
		{"transpose table rows and columns in nushell", "transpose"},
		{"convert a table into a record in nushell", "transpose --header-row"},
		{"convert a table to a Markdown table in nushell", "to md"},
		{"convert a table to CSV in nushell", "to csv"},
		{"convert a table to JSON in nushell", "to json"},
		{"convert a value to nushell object notation in nushell", "to nuon"},
		{"save a table to a SQLite database in nushell", "into sqlite"},
		{"run SQL against a SQLite database in nushell", "query db"},
		{"join two tables on a column in nushell", "join"},
		{"read a field from a JSON file in nushell", "get"},
		{"flatten nested JSON records in nushell", "flatten"},
		{"parse XML into nushell data in nushell", "from xml"},
		{"parse a URL-encoded form into a record in nushell", "from url"},
		{"split file contents into non-empty lines in nushell", "lines --skip-empty"},
		{"detect columns in plain text in nushell", "detect columns"},
		{"split file lines into columns in nushell", "split column"},
		{"read newline-delimited JSON in nushell", "from json"},
		{"save structured data as JSON in nushell", "to json | save"},
		{"save structured data as CSV in nushell", "to csv | save"},
		{"read a file as raw text in nushell", "open --raw"},
		{"convert a path to an absolute path in nushell", "path expand"},
		{"join path components in nushell", "path join"},
		{"get the basename of a path in nushell", "path basename"},
		{"get the directory of a path in nushell", "path dirname"},
		{"get the extension of a path in nushell", "path parse | get extension"},
		{"check whether a path exists in nushell", "path exists"},
		{"show whether a path is a file, directory, or symlink in nushell", "path type"},
		{"make a path relative to another directory in nushell", "path relative-to"},
		{"split a path into its components in nushell", "path split"},
		{"find files by extension recursively in nushell", "glob '**/*.{{ext}}'"},
		{"find files matching a name pattern in nushell", "glob '**/*{{pattern}}*'"},
		{"limit a recursive glob to a depth in nushell", "--depth"},
		{"find files without directories in nushell", "--no-dir"},
		{"exclude paths from a glob in nushell", "--exclude"},
		{"list the largest files in a directory in nushell", "sort-by size --reverse"},
		{"find files larger than a size in nushell", "where size >"},
		{"find files modified since a duration in nushell", "where modified >"},
		{"sort files by modification time in nushell", "sort-by modified"},
		{"group files by extension in nushell", "group-by extension"},
		{"show a histogram of file types in nushell", "histogram type"},
		{"show disk usage of a directory in nushell", "du {{path}}"},
		{"show disk usage by immediate subdirectory in nushell", "--max-depth 1"},
		{"create a temporary directory in nushell", "mktemp --directory"},
		{"create a temporary file with an extension in nushell", "--suffix"},
		{"write text to a file in nushell", "save {{path}}"},
		{"append text to a file in nushell", "save --append"},
		{"overwrite a file with pipeline output in nushell", "save --force"},
		{"run a command when a file changes in nushell", "watch"},
		{"open the nushell configuration file", "config nu"},
		{"open the nushell environment configuration file", "config env"},
		{"reset nushell configuration to defaults", "config reset"},
		{"reload the nushell configuration", "source ~/.config/nushell/config.nu"},
		{"create an immutable variable in nushell", "let"},
		{"create a mutable variable in nushell", "mut"},
		{"create a parse-time constant in nushell", "const"},
		{"set an environment variable in nushell", "$env."},
		{"run a command with a temporary environment variable in nushell", "with-env"},
		{"load environment variables from a record in nushell", "load-env"},
		{"hide an environment variable in nushell", "hide-env"},
		{"list environment variable names in nushell", "$env | columns"},
		{"read an environment variable with a fallback in nushell", "get --ignore-errors"},
		{"prepend a directory to PATH in nushell", "prepend"},
		{"remove duplicate PATH entries in nushell", "uniq"},
		{"create a command alias in nushell", "alias"},
		{"define a custom command in nushell", "def {{name}}"},
		{"define a custom command with rest arguments in nushell", "..."},
		{"define a command that changes the current directory in nushell", "def --env"},
		{"load command definitions from a nushell script", "source {{path}}"},
		{"load environment variables from a nushell script", "source-env"},
		{"create a nushell module in nushell", "module"},
		{"import all definitions from a nushell module", "use {{module}} *"},
		{"activate a nushell module as an overlay", "overlay use"},
		{"remove an active nushell overlay", "overlay hide"},
		{"list loaded nushell modules", "scope modules"},
		{"list commands in the current nushell scope", "scope commands"},
		{"list aliases in the current nushell scope", "scope aliases"},
		{"list variables in the current nushell scope", "scope variables"},
		{"find the path of a command in nushell", "which"},
		{"prompt for input in nushell", "input '"},
		{"choose one item from a list in nushell", "input list"},
		{"choose several items from a list in nushell", "--multi"},
		{"listen for a keypress in nushell", "input listen"},
		{"show the current nushell command line", "commandline"},
		{"replace the current nushell command line", "--replace"},
		{"insert text at the nushell cursor", "--insert"},
		{"search nushell command history", "history | where"},
		{"show the last nushell commands", "history | last"},
		{"clear nushell command history", "history --clear"},
		{"list available nushell keybinding options", "keybindings list"},
		{"show the default nushell keybindings", "keybindings default"},
		{"show the terminal width and height in nushell", "term size"},
		{"capture the output and exit code of a command in nushell", "complete"},
		{"run an external command while bypassing nushell aliases", "^{{"},
		{"replace nushell with another process", "exec"},
		{"run a command conditionally in nushell", "if"},
		{"match a value against patterns in nushell", "match"},
		{"catch an error and print its message in nushell", "catch"},
		{"create a custom error in nushell", "error make"},
		{"loop over a list in nushell", "for"},
		{"loop while a condition is true in nushell", "while"},
		{"read and write the same file in nushell", "collect"},
		{"generate a sequence with a closure in nushell", "generate"},
		{"iterate over record key-value pairs in nushell", "items"},
		{"format table rows into strings in nushell", "format pattern"},
		{"pad a string to a fixed width in nushell", "fill"},
		{"check whether nushell is running as root", "is-admin"},
		{"check whether nushell output is a terminal", "is-terminal"},
		{"show nushell system information", "sys"},
		{"show CPU information in nushell", "sys cpu"},
		{"show memory information in nushell", "sys mem"},
		{"show disk information in nushell", "sys disks"},
		{"show network interface information in nushell", "sys net"},
		{"show logged-in users in nushell", "sys users"},
		{"show system temperatures in nushell", "sys temp"},
		{"show the processes using the most CPU in nushell", "sort-by cpu"},
		{"show the processes using the most memory in nushell", "sort-by mem"},
		{"find a process by name in nushell", "ps | where"},
		{"find a free TCP port in nushell", "port {{start}}"},
		{"show the current username in nushell", "whoami"},
		{"show operating system information in nushell", "uname"},
		{"show the current date and time in nushell", "date now"},
		{"format the current date in nushell", "format date"},
		{"parse a date string in nushell", "into datetime"},
		{"show how long ago a date was in nushell", "date humanize"},
		{"convert the current time to another timezone in nushell", "date to-timezone"},
		{"convert a date into a record in nushell", "date to-record"},
		{"list the next days in nushell", "seq date"},
		{"sum a list of numbers in nushell", "math sum"},
		{"average a list of numbers in nushell", "math avg"},
		{"find the median of a list of numbers in nushell", "math median"},
		{"find the smallest number in a list in nushell", "math min"},
		{"find the largest number in a list in nushell", "math max"},
		{"round a number to a precision in nushell", "math round"},
		{"calculate a square root in nushell", "math sqrt"},
		{"calculate standard deviation in nushell", "math stddev"},
		{"calculate variance in nushell", "math variance"},
		{"generate a random integer in nushell", "random int"},
		{"generate a random alphanumeric string in nushell", "random chars"},
		{"generate a random UUID in nushell", "random uuid"},
		{"shuffle a list in nushell", "shuffle"},
		{"convert a hexadecimal string to an integer in nushell", "into int --radix"},
		{"format a byte count as megabytes in nushell", "format filesize MB"},
		{"convert seconds to a duration in nushell", "into duration"},
		{"base64 encode a string in nushell", "encode base64"},
		{"base64 decode a string in nushell", "decode base64"},
		{"hex encode a string in nushell", "encode hex"},
		{"hex decode a string in nushell", "decode hex"},
		{"hash a string with SHA-256 in nushell", "hash sha256"},
		{"hash a file with SHA-256 in nushell", "open --raw {{path}} | hash sha256"},
		{"URL encode a string in nushell", "url encode"},
		{"URL decode a string in nushell", "url decode"},
		{"parse a URL into its components in nushell", "url parse"},
		{"build a URL query string from a record in nushell", "url build-query"},
		{"fetch a URL with an HTTP GET request in nushell", "http get"},
		{"send custom headers with an HTTP GET request in nushell", "--headers"},
		{"send JSON with an HTTP POST request in nushell", "http post"},
		{"download a file with an HTTP GET request in nushell", "save"},
		{"set a timeout for an HTTP request in nushell", "--max-time"},
		{"show the full HTTP response in nushell", "--full"},
		{"ignore TLS certificate errors in an HTTP request in nushell", "--insecure"},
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

func TestLinuxRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"show the environment variables of a process", "/proc/{{pid}}/environ"},
		{"show the working directory of a process", "/proc/{{pid}}/cwd"},
		{"show the executable path of a process", "/proc/{{pid}}/exe"},
		{"list the file descriptors of a process", "/proc/{{pid}}/fd"},
		{"show the resource limits of a process", "/proc/{{pid}}/limits"},
		{"show the io statistics of a process", "/proc/{{pid}}/io"},
		{"show the status of a process", "/proc/{{pid}}/status"},
		{"wait for a process to finish", "tail --pid"},
		{"list the child processes of a process", "pgrep -P"},
		{"show how long a process has been running", "etime"},
		{"show the number of threads in a process", "nlwp"},
		{"find files modified in the last 30 minutes", "-mmin"},
		{"find files changed in the last 30 minutes", "-cmin"},
		{"find files accessed in the last 30 minutes", "-amin"},
		{"find files owned by no user", "-nouser"},
		{"find files owned by no group", "-nogroup"},
		{"find symlinks pointing to a directory", "-lname"},
		{"show a path relative to another directory", "--relative-to"},
		{"show the mount tree", "findmnt --tree"},
		{"show the filesystem type of a path", "FSTYPE"},
		{"show the mount options of a path", "OPTIONS"},
		{"show mount entries from fstab", "--fstab"},
		{"show mounts as json", "findmnt --json"},
		{"show a mount by its source device", "findmnt -S"},
		{"monitor mount and unmount events", "--poll"},
		{"create a ram disk", "mount -t tmpfs"},
		{"show mounted filesystems as a table", "mount | column -t"},
		{"show filesystems that are more than 80 percent full", "$5+0 > {{count}}"},
		{"show total disk space across all filesystems", "df -h --total"},
		{"show the inode number of a file", "stat -c '%i"},
		{"show block devices as key value pairs", "lsblk -P"},
		{"show full device paths for block devices", "lsblk -p"},
		{"create and enable a swap file", "mkswap"},
		{"show the io scheduler for a disk", "queue/scheduler"},
		{"set the io scheduler for a disk", "tee /sys/block"},
		{"show the kernel boot parameters", "/proc/cmdline"},
		{"show the current cpu frequency of each core", "cpu MHz"},
		{"check whether a file contains a string with grep", "grep -q"},
		{"list files that do not contain a pattern", "grep -rL"},
		{"extract text after a pattern with grep pcre", "grep -oP"},
		{"sort months chronologically", "sort -M"},
		{"check whether a json string is valid", "jq -e"},
		{"merge two json objects", "jq -s"},
		{"convert json to tsv", "@tsv"},
		{"show all local ip addresses", "hostname -I"},
		{"show the ssh configuration for a host", "ssh -G"},
		{"show the ssh host key fingerprint with ssh-keyscan", "ssh-keyscan"},
		{"show the last shutdown times", "last -x"},
		{"create a detached gpg signature for a file", "--detach-sign"},
		{"verify a certificate against a ca bundle", "openssl verify"},
		{"show the operating system release information", "/etc/os-release"},
		{"show the gpu model and its kernel driver", "lspci"},
		{"show the current cpu governor", "scaling_governor"},
		{"set the cpu governor to performance", "echo performance"},
		{"show the password of a saved wifi network", "802-11-wireless-security.psk"},
		{"show when a domain registration expires", "whois"},
		{"retry a failed request", "--retry"},
		{"set a timeout for a request", "--connect-timeout"},
		{"send a json body with curl", "curl --json"},
		{"trust a custom ca certificate", "--cacert"},
		{"download a file using the server's filename", "curl -OJ"},
		{"skip files that already exist", "wget -nc"},
		{"search the journal for a pattern", "journalctl -g"},
		{"rotate the system journal", "--rotate"},
		{"limit the journal to a maximum size", "--vacuum-size"},
		{"show the journal as json", "journalctl -o json"},
		{"show the current user's journal", "journalctl --user"},
		{"verify a systemd unit file", "systemd-analyze verify"},
		{"run a command after a delay with systemd", "--on-active"},
		{"run a command in a memory limited scope", "MemoryMax"},
		{"show the main pid of a service", "MainPID"},
		{"keep user services running after logout", "enable-linger"},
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

func TestOSXRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "osx", "zsh")

	tests := []struct {
		query string
		want  string
	}{
		{"Show battery cycle count and capacity on a laptop", `ioreg -rn AppleSmartBattery | grep -E '"(CycleCount|DesignCapacity|MaxCapacity)"'`},
		{"Show the number of CPU cores", `sysctl -n hw.ncpu`},
		{"Show the amount of physical memory in bytes", `sysctl -n hw.memsize`},
		{"Show the last boot time", `sysctl -n kern.boottime`},
		{"Show what is preventing the Mac from sleeping", `pmset -g assertions`},
		{"Show the CPU thermal pressure", `pmset -g therm`},
		{"Schedule a one-time sleep", `sudo pmset schedule sleep "{{datetime}}"`},
		{"Cancel all scheduled sleep and wake events", `sudo pmset schedule cancelall`},
		{"Enable Low Power Mode on battery power", `sudo pmset -b lowpowermode 1`},
		{"Run the daily, weekly, and monthly maintenance scripts", `sudo periodic daily weekly monthly`},
		{"Free inactive memory", `sudo purge`},
		{"Collect a system diagnostics bundle", `sudo sysdiagnose -f {{destination}}`},
		{"Profile a process for a set duration with sample", `sudo sample {{pid}} {{seconds}} -file {{destination}}`},
		{"Show a process's virtual memory map with vmmap", `vmmap -summary {{pid}}`},
		{"List heap allocations for a process", `heap {{pid}}`},
		{"Trace short-lived process launches", `sudo execsnoop`},
		{"Trace disk I/O requests", `sudo iosnoop`},
		{"List connected USB devices", `system_profiler SPUSBDataType`},
		{"List displays and graphics cards", `system_profiler SPDisplaysDataType`},
		{"Show Wi-Fi hardware and network details", `system_profiler SPAirPortDataType`},
		{"List installed applications", `system_profiler SPApplicationsDataType`},
		{"List audio devices", `system_profiler SPAudioDataType`},
		{"List Bluetooth devices on macOS", `system_profiler SPBluetoothDataType`},
		{"Show power and battery details", `system_profiler SPPowerDataType`},
		{"List APFS containers and volumes", `diskutil apfs list`},
		{"Show detailed information about a disk volume with diskutil", `diskutil info {{volume}}`},
		{"Verify a volume", `diskutil verifyVolume {{volume}}`},
		{"List APFS snapshots for a volume", `diskutil apfs listSnapshots {{volume}}`},
		{"List local Time Machine snapshots", `tmutil listlocalsnapshots /`},
		{"Show configured Time Machine destinations", `tmutil destinationinfo`},
		{"Exclude a path from Time Machine backups", `sudo tmutil addexclusion {{path}}`},
		{"Check whether a path is excluded from Time Machine", `tmutil isexcluded {{path}}`},
		{"Show the latest Time Machine backup", `tmutil latestbackup`},
		{"List Time Machine backups", `tmutil listbackups`},
		{"Create a blank macOS disk image with hdiutil", `hdiutil create -size {{size}} -fs APFS -volname {{name}} {{destination}}`},
		{"Convert a disk image to compressed read-only format", `hdiutil convert {{path}} -format UDZO -o {{destination}}`},
		{"Resize a disk image", `hdiutil resize -size {{size}} {{path}}`},
		{"Mount a disk image without opening Finder", `hdiutil attach -nobrowse -readonly {{path}}`},
		{"Add a folder to the Spotlight index", `mdimport {{path}}`},
		{"Create a macOS zip archive that preserves resource forks with ditto", `ditto -c -k --sequesterRsrc --keepParent {{path}} {{destination}}`},
		{"Stop macOS from writing .DS_Store files on network volumes", `defaults write com.apple.desktopservices DSDontWriteNetworkStores -bool true`},
		{"Stop macOS from writing .DS_Store files on USB volumes", `defaults write com.apple.desktopservices DSDontWriteUSBStores -bool true`},
		{"Flush the DNS cache", `sudo dscacheutil -flushcache; sudo killall -HUP mDNSResponder`},
		{"Show the DNS servers for a network service", `networksetup -getdnsservers "{{network_service}}"`},
		{"Set DNS servers for a network service", `sudo networksetup -setdnsservers "{{network_service}}" {{dns1}} {{dns2}}`},
		{"Reset DNS servers for a network service to DHCP", `sudo networksetup -setdnsservers "{{network_service}}" Empty`},
		{"List hardware network ports", `networksetup -listallhardwareports`},
		{"Turn Wi-Fi off", `networksetup -setairportpower {{en0}} off`},
		{"Turn Wi-Fi on", `networksetup -setairportpower {{en0}} on`},
		{"List saved Wi-Fi networks", `networksetup -listpreferredwirelessnetworks {{en0}}`},
		{"Forget a saved Wi-Fi network", `sudo networksetup -removepreferredwirelessnetwork {{en0}} "{{ssid}}"`},
		{"List network locations", `networksetup -listlocations`},
		{"Switch to a network location", `networksetup -switchtolocation "{{location}}"`},
		{"Show full DHCP information for an interface", `ipconfig getsummary {{en0}}`},
		{"Renew the DHCP lease for an interface", `sudo ipconfig set {{en0}} DHCP`},
		{"Show Wi-Fi signal and connection diagnostics", `sudo wdutil info`},
		{"Show the default gateway", `route -n get default`},
		{"List VPN connections", `scutil --nc list`},
		{"Start a VPN connection", `scutil --nc start "{{vpn_name}}"`},
		{"Stop a VPN connection", `scutil --nc stop "{{vpn_name}}"`},
		{"Show the local hostname", `scutil --get LocalHostName`},
		{"Set the local hostname", `sudo scutil --set LocalHostName {{name}}`},
		{"Discover AirPlay devices with Bonjour on the local network", `dns-sd -B _airplay._tcp local`},
		{"Browse for IPP printers on the local network", `dns-sd -B _ipp._tcp local`},
		{"Show the application firewall state", `sudo /usr/libexec/ApplicationFirewall/socketfilterfw --getglobalstate`},
		{"List the packet filter firewall rules", `sudo pfctl -sr`},
		{"Show the packet filter state table", `sudo pfctl -ss`},
		{"Show packet filter statistics", `sudo pfctl -s info`},
		{"Check whether remote login is enabled", `sudo systemsetup -getremotelogin`},
		{"Disable remote login", `sudo systemsetup -setremotelogin off`},
		{"Show the current time zone", `sudo systemsetup -gettimezone`},
		{"Empty the Trash", `osascript -e 'tell application "Finder" to empty trash'`},
		{"Set the desktop wallpaper", `osascript -e 'tell application "Finder" to set desktop picture to POSIX file "{{path}}"'`},
		{"Set the output volume", `osascript -e 'set volume output volume {{volume}}'`},
		{"Mute the audio output", `osascript -e 'set volume output muted true'`},
		{"Show a desktop notification", `osascript -e 'display notification "{{message}}" with title "{{title}}"'`},
		{"List running graphical applications", `osascript -e 'tell application "System Events" to get name of every process whose background only is false'`},
		{"Show the current Finder folder", `osascript -e 'tell application "Finder" to get POSIX path of (target of front window as alias)'`},
		{"Eject all ejectable disks", `osascript -e 'tell application "Finder" to eject (every disk whose ejectable is true)'`},
		{"List login items", `osascript -e 'tell application "System Events" to get the name of every login item'`},
		{"Open a URL in the default browser", `open "{{url}}"`},
		{"Open a file with a specific application", `open -a "{{app}}" {{path}}`},
		{"Open an application and wait for it to exit", `open -W -a "{{app}}"`},
		{"Launch an application with arguments", `open -a "{{app}}" --args {{arguments}}`},
		{"Open a file in the default text editor", `open -t {{path}}`},
		{"Show the bundle ID of the frontmost application", `lsappinfo info -only bundleID $(lsappinfo front)`},
		{"Show the name of the frontmost application", `lsappinfo info -only name $(lsappinfo front)`},
		{"Resize an image on macOS to fit within a maximum dimension", `sips -Z {{max_dimension}} {{path}} --out {{destination}}`},
		{"Rotate an image", `sips -r {{degrees}} {{path}} --out {{destination}}`},
		{"Set the JPEG quality of an image", `sips -s format jpeg -s formatOptions {{quality}} {{path}} --out {{destination}}`},
		{"Set the DPI of an image", `sips -s dpiWidth {{dpi}} -s dpiHeight {{dpi}} {{path}} --out {{destination}}`},
		{"Flip an image horizontally on macOS", `sips -f horizontal {{path}} --out {{destination}}`},
		{"Crop an image to a specific size", `sips --cropToHeightWidth {{height}} {{width}} {{path}} --out {{destination}}`},
		{"Convert an iconset folder to an icns file", `iconutil -c icns {{icon.iconset}}`},
		{"Extract icons from an icns file", `iconutil -c iconset {{icon.icns}}`},
		{"Take a screenshot to the clipboard", `screencapture -c`},
		{"Take a screenshot of a specific window", `screencapture -l {{window_id}} {{path}}`},
		{"Take a silent screenshot of a screen region", `screencapture -x -R {{x}},{{y}},{{width}},{{height}} {{path}}`},
		{"Take a screenshot in JPEG format", `screencapture -t jpg {{path}}`},
		{"Convert audio to AAC in an M4A container", `afconvert -f m4af -d aac {{path}} {{destination}}`},
		{"Convert audio to 16-bit WAV", `afconvert -f WAVE -d LEI16 {{path}} {{destination}}`},
		{"Play an audio file at half volume on macOS", `afplay -v {{volume}} {{path}}`},
		{"Convert a document to DOCX", `textutil -convert docx {{path}}`},
		{"Read a password from the keychain", `security find-generic-password -a {{account}} -s {{service}} -w`},
		{"Store a password in the keychain", `security add-generic-password -a {{account}} -s {{service}} -w {{password}}`},
		{"Read an internet password from the keychain", `security find-internet-password -s {{host}} -w`},
		{"List code signing identities", `security find-identity -v -p codesigning`},
		{"Show the default keychain", `security default-keychain`},
		{"Lock the default keychain", `security lock-keychain`},
		{"Unlock the default keychain", `security unlock-keychain`},
		{"Make a keychain lock after 15 minutes", `security set-keychain-settings -lut {{seconds}}`},
		{"Show the signature details of an application", `codesign -dvvv {{app}}`},
		{"Show the entitlements of an application", `codesign -d --entitlements :- {{app}}`},
		{"Ad-hoc sign an application", `codesign --force --deep --sign - {{app}}`},
		{"Verify an application signature strictly", `codesign --verify --deep --strict {{app}}`},
		{"Show the Gatekeeper status", `spctl --status`},
		{"Check whether an application is allowed by Gatekeeper", `spctl --assess --verbose {{app}}`},
		{"Show the quarantine attribute of a file", `xattr -p com.apple.quarantine {{path}}`},
		{"List local user accounts", `dscl . -list /Users`},
		{"Show the details of a user account", `dscl . -read /Users/{{user}}`},
		{"List local groups", `dscl . -list /Groups`},
		{"Add a user to a group", `sudo dseditgroup -o edit -a {{user}} -t user {{group}}`},
		{"Remove a user from a group", `sudo dseditgroup -o edit -d {{user}} -t user {{group}}`},
		{"Check a macOS user's secure token status with sysadminctl", `sysadminctl -secureTokenStatus {{user}}`},
		{"Load a per-user launch agent in the GUI domain with launchctl bootstrap", `launchctl bootstrap gui/$(id -u) {{path}}`},
		{"Unload a per-user launch agent from the GUI domain with launchctl bootout", `launchctl bootout gui/$(id -u)/{{label}}`},
		{"Restart a launch agent", `launchctl kickstart -k gui/$(id -u)/{{label}}`},
		{"Show a launch agent's configuration with launchctl print", `launchctl print gui/$(id -u)/{{label}}`},
		{"Show the system launchd domain", `sudo launchctl print system`},
		{"Show disabled system services", `sudo launchctl print-disabled system`},
		{"List running launchd services", `launchctl list | awk '$1 != "-"'`},
		{"load a system daemon", `sudo launchctl bootstrap system {{path}}`},
		{"unload a system daemon", `sudo launchctl bootout system {{path}}`},
		{"Restart a system daemon", `sudo launchctl kickstart -k system/{{label}}`},
		{"List available iOS simulators", `xcrun simctl list devices`},
		{"Boot an iOS simulator", `xcrun simctl boot "{{device}}"`},
		{"Shut down all iOS simulators", `xcrun simctl shutdown all`},
		{"Erase all iOS simulators", `xcrun simctl erase all`},
		{"Take a screenshot of a booted simulator", `xcrun simctl io booted screenshot {{destination}}`},
		{"Open a URL in a booted simulator", `xcrun simctl openurl booted "{{url}}"`},
		{"Install an application in a booted simulator", `xcrun simctl install booted {{app}}`},
		{"Launch an application in a booted simulator", `xcrun simctl launch booted {{bundle_id}}`},
		{"Show the data container of a simulator application", `xcrun simctl get_app_container booted {{bundle_id}} data`},
		{"Send a push notification to a simulator application", `xcrun simctl push booted {{bundle_id}} {{payload}}`},
		{"Grant a privacy permission to a simulator application", `xcrun simctl privacy booted grant {{service}} {{bundle_id}}`},
		{"List the schemes and targets of an Xcode project", `xcodebuild -list`},
		{"Show the build settings of an Xcode project with xcodebuild", `xcodebuild -showBuildSettings`},
		{"Resolve Swift package dependencies", `xcodebuild -resolvePackageDependencies`},
		{"Show the available destinations for a scheme", `xcodebuild -showdestinations -scheme {{scheme}}`},
		{"Run tests for a scheme on a simulator", `xcodebuild test -scheme {{scheme}} -destination 'platform=iOS Simulator,name={{device}}'`},
		{"Submit an archive for notarization", `xcrun notarytool submit {{path}} --keychain-profile {{profile}} --wait`},
		{"Staple a notarization ticket to an application", `xcrun stapler staple {{app}}`},
		{"Validate a stapled notarization ticket", `xcrun stapler validate {{app}}`},
		{"Show the libraries linked by a binary", `otool -L {{binary}}`},
		{"Show the exported symbols of a binary", `nm -gU {{binary}}`},
		{"List connected Apple devices", `xcrun devicectl list devices`},
		{"Show hidden files in Finder", `defaults write com.apple.finder AppleShowAllFiles -bool true; killall Finder`},
		{"Hide hidden files in Finder", `defaults write com.apple.finder AppleShowAllFiles -bool false; killall Finder`},
		{"Show all filename extensions in Finder on macOS", `defaults write NSGlobalDomain AppleShowAllExtensions -bool true; killall Finder`},
		{"Show the Finder path bar", `defaults write com.apple.finder ShowPathbar -bool true; killall Finder`},
		{"Show the Finder status bar", `defaults write com.apple.finder ShowStatusBar -bool true; killall Finder`},
		{"Search the current folder by default in macOS Finder", `defaults write com.apple.finder FXDefaultSearchScope -string SCcf; killall Finder`},
		{"Sort folders before files in macOS Finder", `defaults write com.apple.finder _FXSortFoldersFirst -bool true; killall Finder`},
		{"Open new Finder windows in column view", `defaults write com.apple.finder FXPreferredViewStyle -string clmv; killall Finder`},
		{"Stop Finder from warning when changing a file extension", `defaults write com.apple.finder FXEnableExtensionChangeWarning -bool false; killall Finder`},
		{"Stop Finder from warning when emptying the Trash", `defaults write com.apple.finder WarnOnEmptyTrash -bool false; killall Finder`},
		{"Enable Dock autohide", `defaults write com.apple.dock autohide -bool true; killall Dock`},
		{"Set the Dock icon size", `defaults write com.apple.dock tilesize -int {{size}}; killall Dock`},
		{"Remove the Dock autohide animation", `defaults write com.apple.dock autohide-time-modifier -float 0; killall Dock`},
		{"Use the scale effect when minimizing windows", `defaults write com.apple.dock mineffect -string scale; killall Dock`},
		{"Minimize windows into their application icons", `defaults write com.apple.dock minimize-to-application -bool true; killall Dock`},
		{"Show only running applications in the Dock", `defaults write com.apple.dock static-only -bool true; killall Dock`},
		{"Hide recent applications in the Dock", `defaults write com.apple.dock show-recents -bool false; killall Dock`},
		{"Move the Dock to the left side of the screen", `defaults write com.apple.dock orientation -string left; killall Dock`},
		{"Set the screenshot save location", `defaults write com.apple.screencapture location {{path}}; killall SystemUIServer`},
		{"Save screenshots as JPEG", `defaults write com.apple.screencapture type jpg; killall SystemUIServer`},
		{"Remove shadows from window screenshots", `defaults write com.apple.screencapture disable-shadow -bool true; killall SystemUIServer`},
		{"Hide the screenshot thumbnail preview", `defaults write com.apple.screencapture show-thumbnail -bool false; killall SystemUIServer`},
		{"Make key repeat faster", `defaults write NSGlobalDomain KeyRepeat -int 2; defaults write NSGlobalDomain InitialKeyRepeat -int 15`},
		{"Disable the accent menu when holding a key", `defaults write NSGlobalDomain ApplePressAndHoldEnabled -bool false`},
		{"Disable automatic capitalization", `defaults write NSGlobalDomain NSAutomaticCapitalizationEnabled -bool false`},
		{"Disable automatic quote substitution", `defaults write NSGlobalDomain NSAutomaticQuoteSubstitutionEnabled -bool false`},
		{"Disable automatic dash substitution", `defaults write NSGlobalDomain NSAutomaticDashSubstitutionEnabled -bool false`},
		{"Expand save panels by default", `defaults write NSGlobalDomain NSNavPanelExpandedStateForSaveMode -bool true`},
		{"Stop new documents from saving to iCloud by default", `defaults write NSGlobalDomain NSDocumentSaveNewDocumentsToCloud -bool false`},
		{"Show the number of physical CPU cores", `sysctl -n hw.physicalcpu`},
		{"Show the current swap usage", `sysctl -n vm.swapusage`},
		{"Show the current memory pressure", `memory_pressure`},
		{"Generate a random number on macOS", `jot -r 1 1 100`},
		{"Create a large empty file on macOS", `mkfile {{size}} {{path}}`},
		{"Prevent the computer from sleeping", `sudo pmset -a sleep 0`},
		{"Disable wake on network access", `sudo pmset -a womp 0`},
		{"Disable Power Nap", `sudo pmset -a powernap 0`},
		{"Export an application's preferences to a file", `defaults export {{domain}} {{path}}`},
		{"Import an application's preferences from a file", `defaults import {{domain}} {{path}}`},
		{"Read a value from a plist file", `/usr/libexec/PlistBuddy -c 'Print :{{key}}' {{path}}`},
		{"Set a value in a plist file", `/usr/libexec/PlistBuddy -c 'Set :{{key}} {{value}}' {{path}}`},
		{"Rebuild the Launch Services database", `/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -kill -r -domain local -domain system -domain user`},
		{"Show the update history", `softwareupdate --history`},
		{"Download a full macOS installer", `softwareupdate --fetch-full-installer --full-installer-version {{version}}`},
		{"Show information about an installed macOS package with pkgutil", `pkgutil --pkg-info {{package_id}}`},
		{"Forget an installed package receipt", `sudo pkgutil --forget {{package_id}}`},
		{"Run a shortcut with an input file", `shortcuts run "{{name}}" -i {{path}}`},
		{"Run a shortcut and save its output", `shortcuts run "{{name}}" -o {{destination}}`},
		{"Show the download source of a file", `mdls -name kMDItemWhereFroms {{path}}`},
		{"List installed Spotlight importers", `mdimport -L`},
		{"Create a new APFS volume", `diskutil apfs addVolume {{container}} APFS {{name}}`},
		{"Restore a file from a Time Machine backup", `sudo tmutil restore {{path}} {{destination}}`},
		{"Create a disk image from a folder", `hdiutil create -srcfolder {{path}} {{destination}}`},
		{"Verify a disk image", `hdiutil verify {{path}}`},
		{"Show the MAC address of an interface", `networksetup -getmacaddress {{en0}}`},
		{"Configure an interface to use DHCP", `sudo networksetup -setdhcp "{{network_service}}"`},
		{"Configure an interface with a static IP address", `sudo networksetup -setmanual "{{network_service}}" {{ip_address}} {{subnet_mask}} {{router}}`},
		{"Check whether Wi-Fi is on", `networksetup -getairportpower {{en0}}`},
		{"Erase the unified system log", `sudo log erase --all`},
		{"Add an application to the login items", `osascript -e 'tell application "System Events" to make login item at end with properties {path:"{{path}}", hidden:false}'`},
		{"Remove an application from the login items", `osascript -e 'tell application "System Events" to delete login item "{{name}}"'`},
		{"Toggle dark mode", `osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to not dark mode'`},
		{"Show the full path in Finder window titles", `defaults write com.apple.finder _FXShowPosixPathInTitle -bool true; killall Finder`},
		{"Show hard drives on the desktop", `defaults write com.apple.finder ShowHardDrivesOnDesktop -bool true; killall Finder`},
		{"Show external disks on the desktop", `defaults write com.apple.finder ShowExternalHardDrivesOnDesktop -bool true; killall Finder`},
		{"Decode a provisioning profile", `security cms -D -i {{path}}`},
		{"Verify a certificate file", `security verify-cert -c {{path}}`},
		{"List installed simulator runtimes", `xcrun simctl list runtimes`},
		{"Terminate an application in a booted simulator", `xcrun simctl terminate booted {{bundle_id}}`},
		{"Uninstall an application from a booted simulator", `xcrun simctl uninstall booted {{bundle_id}}`},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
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

func TestElvishRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "elvish")

	tests := []struct {
		query string
		want  string
	}{
		{"create a variable in elvish", "var name = 'value'"},
		{"reload the elvish configuration", "source ~/.config/elvish/rc.elv"},
		{"add a directory to path in elvish", "set paths = [$@paths ~/bin]"},
		{"sort a list in reverse order in elvish", "order &reverse"},
		{"split a string on a delimiter in elvish", "str:split"},
		{"join a list into a string in elvish", "str:join"},
		{"remove consecutive duplicates from a list in elvish", "compact"},
		{"read all input into a single string in elvish", "slurp"},
		{"parse json in elvish", "from-json"},
		{"convert a path to an absolute path in elvish", "path:abs"},
		{"create a temporary directory in elvish", "path:temp-dir"},
		{"generate a random integer in elvish", "randint"},
		{"catch an error in elvish", "try {"},
		{"bind a key in elvish insert mode", "edit:insert:binding"},
		{"measure how long a command takes in elvish", "benchmark {"},
		{"show the current directory in elvish", "put $pwd"},
		{"check whether a path is a directory in elvish", "path:is-dir"},
		{"find regular expression matches in elvish", "re:find"},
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

func TestXonshRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "xonsh")

	tests := []struct {
		query string
		want  string
	}{
		{"run a xonsh command from another shell", "xonsh -c"},
		{"set a variable in xonsh", "$NAME = 'value'"},
		{"delete a variable in xonsh", "del $NAME"},
		{"prepend a directory to path in xonsh", "$PATH.insert"},
		{"create an alias in xonsh", "aliases['ll']"},
		{"capture command output as a string in xonsh", "output = $("},
		{"run a subprocess explicitly in xonsh", "$[ls -l]"},
		{"insert a python value into a command in xonsh", "echo @(name)"},
		{"glob files with a glob literal in xonsh", "g`*.py`"},
		{"create a directory with pathlib in xonsh", "mkdir"},
		{"parse json from a command in xonsh", "json.loads"},
		{"fetch and parse json in xonsh", "$(@json"},
		{"parse yaml in xonsh", "$(@yaml"},
		{"reload the xonsh configuration", "source ~/.xonshrc"},
		{"show how xonsh parses a command", "showcmd"},
		{"replace xonsh with another process", "xexec"},
		{"check whether a path exists in xonsh", ".exists()"},
		{"return command output as a list of lines in xonsh", "$XONSH_SUBPROC_OUTPUT_FORMAT"},
		{"set a custom prompt in xonsh", "$PROMPT"},
		{"show command history in xonsh", "history show"},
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

func TestMurexRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s := search.New(&index.Index{Entries: entries}, nil, "linux", "murex")

	tests := []struct {
		query string
		want  string
	}{
		{"run a murex command from another shell", "murex -c"},
		{"create a variable in murex", "$foo = \"bar\""},
		{"create a global variable in murex", "$GLOBAL.foo"},
		{"set an environment variable in murex", "$ENV.foo"},
		{"create an array in murex", "%[a b c]"},
		{"create an object in murex", "%{ key: value }"},
		{"loop over an array in murex", "foreach"},
		{"loop over a map in murex", "formap"},
		{"use a switch statement in murex", "switch $foo"},
		{"stop a pipeline on the first error in murex", "trypipe"},
		{"find files by glob in murex", "g *.txt"},
		{"find files by regular expression in murex", "rx '"},
		{"list symbolic links in murex", "f +s"},
		{"format data as json in murex", "format json"},
		{"read a nested field from structured data in murex", "[[.path.to.element]]"},
		{"reverse a list in murex", "mtac"},
		{"join a list into a string in murex", "mjoin"},
		{"filter list items by regular expression in murex", "regexp 'm/"},
		{"define a function with arguments in murex", "function greet (name: str)"},
		{"reload the murex configuration", "source ~/.murex_profile"},
		{"show the number of cpu cores in murex", "cpucount"},
		{"escape a url in murex", "escurl"},
		{"show pipe telemetry in murex", "pt"},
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
