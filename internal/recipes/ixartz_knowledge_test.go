package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestIxartzKnowledgeRecipeTricksRank covers command-line, macOS, Git, Nix,
// and zsh tips harvested from the ixartz fork of Nikita Voloboev's knowledge
// wiki. Queries are written the way a reader would ask for the tip.
func TestIxartzKnowledgeRecipeTricksRank(t *testing.T) {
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
			name:     "kubectl describe failed pods",
			platform: "linux",
			shell:    "bash",
			query:    "show why kubernetes pods failed",
			want:     "kubectl describe pods",
		},
		{
			name:     "kubectl services all namespaces",
			platform: "linux",
			shell:    "bash",
			query:    "list kubernetes services in every namespace",
			want:     "kubectl get svc --all-namespaces",
		},
		{
			name:     "kubectl port forward",
			platform: "linux",
			shell:    "bash",
			query:    "forward a local port to a kubernetes pod",
			want:     "kubectl port-forward",
		},
		{
			name:     "vscode extensions",
			platform: "linux",
			shell:    "bash",
			query:    "list installed vs code extensions",
			want:     "code --list-extensions",
		},
		{
			name:     "ngrok local server",
			platform: "linux",
			shell:    "bash",
			query:    "share a local web server on the internet",
			want:     "ngrok http",
		},
		{
			name:     "gpg public keys",
			platform: "linux",
			shell:    "bash",
			query:    "list public gpg keys",
			want:     "gpg --list-keys",
		},
		{
			name:     "gpg secret key ids",
			platform: "linux",
			shell:    "bash",
			query:    "list secret gpg keys with long ids",
			want:     "gpg --list-secret-keys --keyid-format LONG",
		},
		{
			name:     "git repack size",
			platform: "linux",
			shell:    "bash",
			query:    "shrink a git repository with deeper delta compression",
			want:     "git repack",
		},
		{
			name:     "git previous commit",
			platform: "linux",
			shell:    "bash",
			query:    "check out the previous commit",
			want:     "git checkout HEAD~",
		},
		{
			name:     "git orphan branch",
			platform: "linux",
			shell:    "bash",
			query:    "create a branch with no history",
			want:     "git checkout --orphan",
		},
		{
			name:     "git config origins",
			platform: "linux",
			shell:    "bash",
			query:    "show where git config values come from",
			want:     "git config --show-origin -l",
		},
		{
			name:     "git pull request",
			platform: "linux",
			shell:    "bash",
			query:    "pull a github pull request by number",
			want:     "git pull origin pull/",
		},
		{
			name:     "git rename remote",
			platform: "linux",
			shell:    "bash",
			query:    "rename a git remote",
			want:     "git remote rename",
		},
		{
			name:     "git signing key",
			platform: "linux",
			shell:    "bash",
			query:    "set the gpg key used to sign commits",
			want:     "git config --global user.signingkey",
		},
		{
			name:     "git reset remote branch",
			platform: "linux",
			shell:    "bash",
			query:    "reset a remote branch to a specific commit",
			want:     "git push -f origin",
		},
		{
			name:     "git diff commits",
			platform: "linux",
			shell:    "bash",
			query:    "show changes between commits",
			want:     "git diff",
		},
		{
			name:     "git reset commit",
			platform: "linux",
			shell:    "bash",
			query:    "reset the branch to a specific commit",
			want:     "git reset --hard",
		},
		{
			name:     "mv verbose",
			platform: "linux",
			shell:    "bash",
			query:    "move files and show each move",
			want:     "mv -v",
		},
		{
			name:     "curl preview",
			platform: "linux",
			shell:    "bash",
			query:    "preview a url without saving it",
			want:     "curl {{url}} | less",
		},
		{
			name:     "man section five",
			platform: "linux",
			shell:    "bash",
			query:    "open section 5 of a manual page",
			want:     "man 5",
		},
		{
			name:     "kill pause process",
			platform: "linux",
			shell:    "bash",
			query:    "pause a process by pid",
			want:     "kill -STOP",
		},
		{
			name:     "shell pid",
			platform: "linux",
			shell:    "bash",
			query:    "print the pid of the current shell",
			want:     "echo $$",
		},
		{
			name:     "last exit code",
			platform: "linux",
			shell:    "bash",
			query:    "show the exit code of the last command",
			want:     "echo $?",
		},
		{
			name:     "list aliases",
			platform: "linux",
			shell:    "bash",
			query:    "list all shell aliases",
			want:     "alias",
		},
		{
			name:     "string bytes",
			platform: "linux",
			shell:    "bash",
			query:    "show the bytes of a string in hex",
			want:     "hexdump -C",
		},
		{
			name:     "string utf16 bytes",
			platform: "linux",
			shell:    "bash",
			query:    "show a string as utf-16 bytes",
			want:     "iconv -f utf-8 -t utf-16",
		},
		{
			name:     "root login shell",
			platform: "linux",
			shell:    "bash",
			query:    "switch to the root user",
			want:     "sudo su -",
		},
		{
			name:     "nix installed packages",
			platform: "linux",
			shell:    "bash",
			query:    "list nix packages",
			want:     "nix-env -q",
		},
		{
			name:     "nix install package",
			platform: "linux",
			shell:    "bash",
			query:    "install a nix package",
			want:     "nix-env -iA",
		},
		{
			name:     "screenshot timestamp",
			platform: "osx",
			shell:    "bash",
			query:    "take a screenshot and save it to the desktop with the date",
			want:     "screencapture -ixoa",
		},
		{
			name:     "copy local ip",
			platform: "osx",
			shell:    "bash",
			query:    "copy my local ip address to the clipboard",
			want:     "ipconfig getifaddr en0",
		},
		{
			name:     "macos version",
			platform: "osx",
			shell:    "bash",
			query:    "show the macos version",
			want:     "SystemVersionStampAsString",
		},
		{
			name:     "reset launchpad",
			platform: "osx",
			shell:    "bash",
			query:    "reset launchpad",
			want:     "ResetLaunchPad",
		},
		{
			name:     "safari tab urls",
			platform: "osx",
			shell:    "bash",
			query:    "list all safari tab urls",
			want:     "URL of tabs of windows",
		},
		{
			name:     "safari page source",
			platform: "osx",
			shell:    "bash",
			query:    "show the html source of the current safari page",
			want:     "source of front document",
		},
		{
			name:     "type text",
			platform: "osx",
			shell:    "bash",
			query:    "type text into the frontmost app",
			want:     "keystroke",
		},
		{
			name:     "press return",
			platform: "osx",
			shell:    "bash",
			query:    "press return in the frontmost app",
			want:     "key code 36",
		},
		{
			name:     "select all text",
			platform: "osx",
			shell:    "bash",
			query:    "select all text in the frontmost app",
			want:     "using command down",
		},
		{
			name:     "admin shell command",
			platform: "osx",
			shell:    "bash",
			query:    "run a command as administrator on mac",
			want:     "with administrator privileges",
		},
		{
			name:     "application path",
			platform: "osx",
			shell:    "bash",
			query:    "show the app bundle path",
			want:     "POSIX path of",
		},
		{
			name:     "alfred search",
			platform: "osx",
			shell:    "bash",
			query:    "open alfred with a search query",
			want:     "to search",
		},
		{
			name:     "chrome active tab url",
			platform: "osx",
			shell:    "bash",
			query:    "get the url of the active chrome tab",
			want:     "activeTab.url()",
		},
		{
			name:     "chrome run javascript",
			platform: "osx",
			shell:    "bash",
			query:    "run javascript in the active chrome tab",
			want:     "activeTab.execute",
		},
		{
			name:     "minimize safari windows",
			platform: "osx",
			shell:    "bash",
			query:    "minimize all safari windows except the front one",
			want:     "miniaturized=true",
		},
		{
			name:     "zsh command origin",
			platform: "linux",
			shell:    "zsh",
			query:    "where is a zsh command defined",
			want:     "whence -v",
		},
		{
			name:     "zsh alt key binding",
			platform: "linux",
			shell:    "zsh",
			query:    "bind an alt key to a command in zsh",
			want:     "bindkey -s",
		},
		{
			name:     "zsh show key binding",
			platform: "linux",
			shell:    "zsh",
			query:    "show what a zsh key is bound to",
			want:     "bindkey '^",
		},
		{
			name:     "zsh list key bindings",
			platform: "linux",
			shell:    "zsh",
			query:    "list all zsh key bindings",
			want:     "bindkey",
		},
		{
			name:     "zsh without rc",
			platform: "linux",
			shell:    "zsh",
			query:    "start zsh without loading config",
			want:     "zsh -f",
		},
		{
			name:     "zsh trace startup",
			platform: "linux",
			shell:    "zsh",
			query:    "trace zsh startup",
			want:     "zsh -x",
		},
		{
			name:     "zsh path commands",
			platform: "linux",
			shell:    "zsh",
			query:    "list all commands on the zsh path",
			want:     "print -l $commands",
		},
		{
			name:     "zsh commands and aliases",
			platform: "linux",
			shell:    "zsh",
			query:    "list all zsh commands and aliases",
			want:     "whence -m",
		},
		{
			name:     "zsh builtins functions commands",
			platform: "linux",
			shell:    "zsh",
			query:    "list zsh builtins functions and commands",
			want:     "print -rl",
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
