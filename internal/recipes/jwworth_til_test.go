package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestJWWorthTILRecipeTricksRank covers command-line tips harvested from
// jwworth/til. The tests use the platform and shell a reader would use when
// following the TIL.
func TestJWWorthTILRecipeTricksRank(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		platform string
		shell    string
		query    string
		want     string
	}{
		{
			name:     "git reverse apply commit",
			platform: "linux",
			shell:    "bash",
			query:    "apply a commit in reverse without committing",
			want:     "git show {{commit}} | git apply -R",
		},
		{
			name:     "git reverse apply one file",
			platform: "linux",
			shell:    "bash",
			query:    "revert one file from a commit in the working tree",
			want:     "git show {{commit}} {{path}} | git apply -R",
		},
		{
			name:     "git delete remote tag",
			platform: "linux",
			shell:    "bash",
			query:    "delete a tag from the remote",
			want:     "git push origin :refs/tags/{{name}}",
		},
		{
			name:     "git force with lease",
			platform: "linux",
			shell:    "bash",
			query:    "force push after a rebase without overwriting other work",
			want:     "git push --force-with-lease",
		},
		{
			name:     "git log since",
			platform: "linux",
			shell:    "bash",
			query:    "show commits since yesterday",
			want:     "git log --since='{{pattern}}'",
		},
		{
			name:     "git log author since midnight",
			platform: "linux",
			shell:    "bash",
			query:    "show today's commits by an author",
			want:     "git log --since=midnight --author='{{pattern}}'",
		},
		{
			name:     "git snapshot stash",
			platform: "linux",
			shell:    "bash",
			query:    "snapshot my work without removing it from the working tree",
			want:     "git stash push -m \"snapshot: $(date)\" && git stash apply \"stash@{0}\"",
		},
		{
			name:     "git check ignore",
			platform: "linux",
			shell:    "bash",
			query:    "show which gitignore rule ignores a file",
			want:     "git check-ignore -v {{path}}",
		},
		{
			name:     "git first commit",
			platform: "linux",
			shell:    "bash",
			query:    "show the first commit in the repository",
			want:     "git rev-list --max-parents=0 HEAD",
		},
		{
			name:     "git first commit contents",
			platform: "linux",
			shell:    "bash",
			query:    "show the full contents of the first commit",
			want:     "git show $(git rev-list --max-parents=0 HEAD)",
		},
		{
			name:     "git reflog",
			platform: "linux",
			shell:    "bash",
			query:    "show recent head movements in git",
			want:     "git reflog",
		},
		{
			name:     "git reflog reset",
			platform: "linux",
			shell:    "bash",
			query:    "undo the last git operation with reflog",
			want:     "git reset --hard HEAD@{1}",
		},
		{
			name:     "postgres array size",
			platform: "linux",
			shell:    "bash",
			query:    "query the size of a postgres array",
			want:     "cardinality",
		},
		{
			name:     "postgres terminate connections",
			platform: "linux",
			shell:    "bash",
			query:    "terminate all postgres database connections",
			want:     "pg_terminate_backend",
		},
		{
			name:     "postgres prepare",
			platform: "linux",
			shell:    "bash",
			query:    "prepare a postgres query",
			want:     "PREPARE",
		},
		{
			name:     "postgres execute",
			platform: "linux",
			shell:    "bash",
			query:    "execute a prepared postgres query",
			want:     "EXECUTE",
		},
		{
			name:     "cat create file",
			platform: "linux",
			shell:    "bash",
			query:    "create a file from standard input with cat",
			want:     "cat > {{path}}",
		},
		{
			name:     "sudo tee append",
			platform: "linux",
			shell:    "bash",
			query:    "append to a write-protected file with sudo",
			want:     "sudo tee -a",
		},
		{
			name:     "watch command",
			platform: "linux",
			shell:    "bash",
			query:    "run a command repeatedly every two seconds",
			want:     "watch {{command}}",
		},
		{
			name:     "tmux source file",
			platform: "linux",
			shell:    "bash",
			query:    "apply the tmux config file",
			want:     "tmux source-file",
		},
		{
			name:     "asdf reshim",
			platform: "linux",
			shell:    "bash",
			query:    "force asdf to rebuild its shims",
			want:     "asdf reshim",
		},
		{
			name:     "lpr print file",
			platform: "linux",
			shell:    "bash",
			query:    "print a file from the command line",
			want:     "lpr {{path}}",
		},
		{
			name:     "lpr copies printer",
			platform: "linux",
			shell:    "bash",
			query:    "print two copies to a specific printer",
			want:     "lpr -# {{count}} -P",
		},
		{
			name:     "autojump open",
			platform: "linux",
			shell:    "bash",
			query:    "jump to a directory and open it in the file manager",
			want:     "jo {{path}}",
		},
		{
			name:     "svgo minify",
			platform: "linux",
			shell:    "bash",
			query:    "minify an svg with svgo",
			want:     "svgo --config svgo.config.js",
		},
		{
			name:     "circleci validate",
			platform: "linux",
			shell:    "bash",
			query:    "validate a circleci configuration locally",
			want:     "circleci config validate",
		},
		{
			name:     "mac md5",
			platform: "osx",
			shell:    "bash",
			query:    "show the md5 checksum of a file on mac",
			want:     "md5 {{path}}",
		},
		{
			name:     "mac pbcopy output",
			platform: "osx",
			shell:    "bash",
			query:    "copy command output to the clipboard on mac",
			want:     "| pbcopy",
		},
		{
			name:     "mac start postgres app",
			platform: "osx",
			shell:    "bash",
			query:    "start postgres app from the command line",
			want:     "/Applications/Postgres.app/Contents/MacOS/Postgres",
		},
		{
			name:     "zsh builtins manual",
			platform: "linux",
			shell:    "zsh",
			query:    "read the manual page for zsh builtins",
			want:     "man zshbuiltins",
		},
		{
			name:     "bash rerun previous",
			platform: "linux",
			shell:    "bash",
			query:    "rerun the previous command",
			want:     "!!",
		},
		{
			name:     "bash rerun history number",
			platform: "linux",
			shell:    "bash",
			query:    "rerun command number 10048 from history",
			want:     "!{{count}}",
		},
		{
			name:     "bash rerun command prefix",
			platform: "linux",
			shell:    "bash",
			query:    "rerun the last command that started with git",
			want:     "!{{pattern}}",
		},
		{
			name:     "lpr job title",
			platform: "linux",
			shell:    "bash",
			query:    "print a file with a readable job title",
			want:     "lpr -T '{{title}}'",
		},
		{
			name:     "git delete tag local and remote",
			platform: "linux",
			shell:    "bash",
			query:    "delete a tag locally and on the remote",
			want:     "git tag -d {{name}} && git push origin :refs/tags/{{name}}",
		},
		{
			name:     "git delete remote tag shorthand",
			platform: "linux",
			shell:    "bash",
			query:    "delete a remote tag with a shorthand refspec",
			want:     "git push origin :{{name}}",
		},
		{
			name:     "vim delete comments",
			platform: "linux",
			shell:    "bash",
			query:    "remove comment lines from a file using vim",
			want:     "vim -c 'g/^\\s*#/d'",
		},
		{
			name:     "vim whole word replace",
			platform: "linux",
			shell:    "bash",
			query:    "replace a whole word without touching longer words in vim",
			want:     "vim -c '%s/\\<{{word}}\\>/{{replacement}}/g'",
		},
		{
			name:     "vim man page",
			platform: "linux",
			shell:    "bash",
			query:    "read a man page inside vim",
			want:     "runtime! ftplugin/man.vim",
		},
		{
			name:     "vim helptags",
			platform: "linux",
			shell:    "bash",
			query:    "rebuild vim help tags for a plugin",
			want:     "vim -c 'helptags {{path}}'",
		},
		{
			name:     "postgres array length dimension",
			platform: "linux",
			shell:    "bash",
			query:    "query the length of a postgres array by dimension",
			want:     "array_length({{column}}, 1)",
		},
		{
			name:     "postgres empty array column default",
			platform: "linux",
			shell:    "bash",
			query:    "add an integer array column that defaults to empty in postgres",
			want:     "integer[] NOT NULL DEFAULT '{}'",
		},
		{
			name:     "postgres deallocate",
			platform: "linux",
			shell:    "bash",
			query:    "deallocate a prepared postgres statement",
			want:     "DEALLOCATE {{statement}}",
		},
		{
			name:     "postgres unlogged table",
			platform: "linux",
			shell:    "bash",
			query:    "create an unlogged postgres table that skips the write ahead log",
			want:     "CREATE UNLOGGED TABLE",
		},
		{
			name:     "postgres revoke connect",
			platform: "linux",
			shell:    "bash",
			query:    "revoke public connect on a postgres database before terminating sessions",
			want:     "REVOKE CONNECT ON DATABASE",
		},
		{
			name:     "rails secret key",
			platform: "linux",
			shell:    "bash",
			query:    "generate a new rails secret key",
			want:     "rake secret",
		},
		{
			name:     "bundle pristine gem",
			platform: "linux",
			shell:    "bash",
			query:    "reset one gem to its pristine state with bundle",
			want:     "bundle pristine {{gem}}",
		},
		{
			name:     "gem update system",
			platform: "linux",
			shell:    "bash",
			query:    "update rubygems itself",
			want:     "gem update --system",
		},
		{
			name:     "gem stale",
			platform: "linux",
			shell:    "bash",
			query:    "list installed gems by last access time",
			want:     "gem stale",
		},
		{
			name:     "react native reset dependencies",
			platform: "osx",
			shell:    "bash",
			query:    "rebuild react native ios dependencies after switching branches",
			want:     "pod deintegrate",
		},
		{
			name:     "ripgrep ruby getters",
			platform: "linux",
			shell:    "bash",
			query:    "find ruby getters that only return an instance variable with ripgrep",
			want:     "rg -P",
		},
		{
			name:     "ctags exclude dependencies",
			platform: "linux",
			shell:    "bash",
			query:    "generate ctags recursively while excluding node_modules",
			want:     "--exclude=node_modules",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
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
