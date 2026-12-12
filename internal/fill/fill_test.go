package fill

import "testing"

func TestFill(t *testing.T) {
	tests := []struct {
		name    string
		command string
		query   string
		want    string
	}{
		{
			name:    "paths are always left to the user",
			command: "tar czf {{path/to/target.tar.gz}} {{path/to/directory}}",
			query:   "archive the folder ~/projects into backup.tar.gz",
			want:    "tar czf {{path/to/target.tar.gz}} {{path/to/directory}}",
		},
		{
			name:    "embedded placeholder is left alone",
			command: "ffmpeg -i {{path/to/input_video}}.avi {{path/to/output_video}}.mp4",
			query:   "convert movie.mp4 to mp4",
			want:    "ffmpeg -i {{path/to/input_video}}.avi {{path/to/output_video}}.mp4",
		},
		{
			name:    "url",
			command: "curl -C - -O {{url}}",
			query:   "resume downloading https://example.com/file.zip",
			want:    "curl -C - -O https://example.com/file.zip",
		},
		{
			name:    "size",
			command: "find . -type f -size +{{size}}",
			query:   "find files larger than 100mb",
			want:    "find . -type f -size +100M",
		},
		{
			name:    "file mode",
			command: "chmod {{mode}} {{path}}",
			query:   "change file permissions to 755",
			want:    "chmod 755 {{path}}",
		},
		{
			name:    "days",
			command: "find . -type f -mtime -{{days}}",
			query:   "list files modified in the last 7 days",
			want:    "find . -type f -mtime -7",
		},
		{
			name:    "host and port",
			command: "nc -zv {{host}} {{port}}",
			query:   "check if port 8080 is open on example.com",
			want:    "nc -zv example.com 8080",
		},
		{
			name:    "ssh user and host",
			command: "ssh {{username}}@{{remote_host}}",
			query:   "connect to example.com as root",
			want:    "ssh root@example.com",
		},
		{
			name:    "preposition is not a username",
			command: "sudo usermod -aG {{group}} {{user}}",
			query:   "add a user to a group",
			want:    "sudo usermod -aG {{group}} {{user}}",
		},
		{
			name:    "username after user",
			command: "sudo usermod -aG {{group}} {{user}}",
			query:   "create user alice",
			want:    "sudo usermod -aG {{group}} alice",
		},
		{
			name:    "service after an action",
			command: "sudo systemctl restart {{service}}",
			query:   "restart nginx",
			want:    "sudo systemctl restart nginx",
		},
		{
			name:    "service after a log phrase",
			command: "journalctl -u {{service}} -f",
			query:   "follow logs for postgresql",
			want:    "journalctl -u postgresql -f",
		},
		{
			name:    "generic service word stays a placeholder",
			command: "sudo systemctl stop {{service}}",
			query:   "stop a service",
			want:    "sudo systemctl stop {{service}}",
		},
		{
			name:    "long option preferred",
			command: "tar {{[-x|--extract]}} {{path/to/archive.tar}}",
			query:   "extract archive.tar",
			want:    "tar --extract {{path/to/archive.tar}}",
		},
		{
			name:    "combined option is not quoted",
			command: "du {{[-ah|--all --human-readable]}} {{path}}",
			query:   "list files human readable",
			want:    "du --all --human-readable {{path}}",
		},
		{
			name:    "value alternative follows the query",
			command: "zoxide init {{bash|elvish|fish|zsh}}",
			query:   "init zoxide for fish",
			want:    "zoxide init fish",
		},
		{
			name:    "value alternative is left without a query choice",
			command: "zoxide init {{bash|elvish|fish|zsh}}",
			query:   "init zoxide",
			want:    "zoxide init {{bash|elvish|fish|zsh}}",
		},
		{
			name:    "value alternative is not matched by a substring",
			command: "zsteg --strings {{first|all|longest|none}} {{path}}",
			query:   "install a package",
			want:    "zsteg --strings {{first|all|longest|none}} {{path}}",
		},
		{
			name:    "value alternative matches a whole word",
			command: "zsteg --strings {{first|all|longest|none}} {{path}}",
			query:   "show all strings",
			want:    "zsteg --strings all {{path}}",
		},
		{
			name:    "quoted pattern stays quoted",
			command: `grep -r "{{pattern}}" {{path}}`,
			query:   `search for TODO in ./src`,
			want:    `grep -r "TODO" {{path}}`,
		},
		{
			name:    "unsafe value is shell quoted",
			command: "grep -r {{pattern}} {{path}}",
			query:   `search for "foo bar" in ./src`,
			want:    "grep -r 'foo bar' {{path}}",
		},
		{
			name:    "value inside double quotes is escaped",
			command: `echo "{{pattern}}"`,
			query:   `search for "$(touch /tmp/pwned)"`,
			want:    `echo "\$(touch /tmp/pwned)"`,
		},
		{
			name:    "value inside a larger double quoted string is escaped",
			command: `echo "prefix {{pattern}}"`,
			query:   `search for "$(touch /tmp/pwned)"`,
			want:    `echo "prefix \$(touch /tmp/pwned)"`,
		},
		{
			name:    "single quotes in a value are escaped",
			command: `echo '{{pattern}}'`,
			query:   `search for "it's fine"`,
			want:    `echo 'it'\''s fine'`,
		},
		{
			name:    "whitespace inside values is preserved",
			command: `echo "{{pattern}}"`,
			query:   `search for "hello  world"`,
			want:    `echo "hello  world"`,
		},
		{
			name:    "a single path does not become the destination",
			command: "cp {{path}} {{destination}}",
			query:   "copy a.txt to the current directory",
			want:    "cp {{path}} {{destination}}",
		},
		{
			name:    "file extensions",
			command: `for f in *.{{old_ext}}; do mv -- "$f" "${f%.*}.{{new_ext}}"; done`,
			query:   "rename all jpg files to png",
			want:    `for f in *.jpg; do mv -- "$f" "${f%.*}.png"; done`,
		},
		{
			name:    "multi-value placeholder remains",
			command: "cp {{path/to/file1 path/to/file2 ...}} .",
			query:   "copy a.txt to the current directory",
			want:    "cp {{path/to/file1 path/to/file2 ...}} .",
		},
		{
			name:    "unknown placeholder remains",
			command: "echo {{something_else}}",
			query:   "say hello",
			want:    "echo {{something_else}}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Fill(tt.command, tt.query); got != tt.want {
				t.Errorf("Fill(%q, %q) = %q, want %q", tt.command, tt.query, got, tt.want)
			}
		})
	}
}

func TestFillForShellPowerShell(t *testing.T) {
	tests := []struct {
		name    string
		shell   string
		command string
		query   string
		want    string
	}{
		{
			name:    "url is single quoted",
			shell:   "powershell",
			command: "Invoke-WebRequest -Uri {{url}} -OutFile {{destination}}",
			query:   "download https://example.com/a?x=1",
			want:    "Invoke-WebRequest -Uri 'https://example.com/a?x=1' -OutFile {{destination}}",
		},
		{
			name:    "single quotes are doubled",
			shell:   "powershell",
			command: `Select-String -Pattern '{{pattern}}' {{path}}`,
			query:   `search for "it's fine"`,
			want:    `Select-String -Pattern 'it''s fine' {{path}}`,
		},
		{
			name:    "top-level single quotes are doubled",
			shell:   "pwsh",
			command: "Write-Output {{pattern}}",
			query:   `search for "it's fine"`,
			want:    `Write-Output 'it''s fine'`,
		},
		{
			name:    "subexpressions are escaped inside double quotes",
			shell:   "ps1",
			command: `Write-Output "{{pattern}}"`,
			query:   `search for "$(touch /tmp/pwned)"`,
			want:    "Write-Output \"`$(touch /tmp/pwned)\"",
		},
		{
			name:    "unsafe values are quoted",
			shell:   "powershell",
			command: "Write-Output {{pattern}}",
			query:   `search for "foo bar"`,
			want:    "Write-Output 'foo bar'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FillForShell(tt.command, tt.query, tt.shell); got != tt.want {
				t.Errorf("FillForShell(%q, %q, %q) = %q, want %q", tt.command, tt.query, tt.shell, got, tt.want)
			}
		})
	}
}

func TestFillForShellCmd(t *testing.T) {
	tests := []struct {
		name    string
		command string
		query   string
		want    string
	}{
		{
			name:    "metacharacters are protected by quotes",
			command: "curl -o {{destination}} {{url}}",
			query:   "download https://example.com/a?x=1&y=2",
			want:    `curl -o {{destination}} "https://example.com/a?x=1&y=2"`,
		},
		{
			name:    "percent expansion is escaped outside quotes",
			command: "echo {{pattern}}",
			query:   `search for "100%"`,
			want:    `echo "100"^%""`,
		},
		{
			name:    "environment variable syntax stays literal",
			command: "echo {{pattern}}",
			query:   `search for "%PATH%"`,
			want:    `echo ""^%"PATH"^%""`,
		},
		{
			name:    "delayed expansion is escaped outside quotes",
			command: "echo {{pattern}}",
			query:   `search for "a!b"`,
			want:    `echo "a"^!"b"`,
		},
		{
			name:    "carets stay literal inside quotes",
			command: "echo {{pattern}}",
			query:   `search for "a^b"`,
			want:    `echo "a^b"`,
		},
		{
			name:    "quotes are escaped for cmd and argv parsing",
			command: "echo {{pattern}}",
			query:   `search for a"b`,
			want:    `echo "a\^"b"`,
		},
		{
			name:    "trailing backslash is doubled",
			command: "echo {{pattern}}",
			query:   `search for "C:\path\"`,
			want:    `echo "C:\path\\"`,
		},
		{
			name:    "unsafe characters inside an existing quote are protected",
			command: `echo "{{pattern}}"`,
			query:   `search for "100%"`,
			want:    `echo "100"^%""`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FillForShell(tt.command, tt.query, "cmd"); got != tt.want {
				t.Errorf("FillForShell(%q, %q, cmd) = %q, want %q", tt.command, tt.query, got, tt.want)
			}
		})
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"simple", "simple"},
		{"path/to/file", "path/to/file"},
		{"~/projects", "~/projects"},
		{"foo bar", "'foo bar'"},
		{"it's", `'it'\''s'`},
		{"", "''"},
	}
	for _, tt := range tests {
		if got := ShellQuote(tt.in); got != tt.want {
			t.Errorf("ShellQuote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestShellQuoteForPowerShell(t *testing.T) {
	tests := []struct{ in, want string }{
		{"simple", "simple"},
		{"foo bar", "'foo bar'"},
		{"it's", `'it''s'`},
		{"", "''"},
	}
	for _, tt := range tests {
		if got := ShellQuoteFor("powershell", tt.in); got != tt.want {
			t.Errorf("ShellQuoteFor(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestShellQuoteForCmd(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "simple", in: "simple", want: "simple"},
		{name: "spaces", in: "foo bar", want: `"foo bar"`},
		{name: "single quote", in: "it's", want: `"it's"`},
		{name: "metacharacter", in: "https://example.com/a?x=1&y=2", want: `"https://example.com/a?x=1&y=2"`},
		{name: "percent", in: "100%", want: `"100"^%""`},
		{name: "environment variable syntax", in: "%PATH%", want: `""^%"PATH"^%""`},
		{name: "caret", in: "a^b", want: `"a^b"`},
		{name: "exclamation", in: "a!b", want: `"a"^!"b"`},
		{name: "quote", in: `a"b`, want: `"a\^"b"`},
		{name: "trailing backslash", in: `C:\path\`, want: `"C:\path\\"`},
		{name: "empty", in: "", want: `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShellQuoteFor("cmd", tt.in); got != tt.want {
				t.Errorf("ShellQuoteFor(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
