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
