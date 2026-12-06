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
