package recipes

import (
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestBaseSystemCommandsRank covers base-system shell, text, file, process,
// service, network, and package recipes. Queries are written the way a reader
// would ask for the operation, not as the recipe description.
//
// Redundant entries are omitted when an existing recipe already covers them,
// including parameter-expansion forms, flag-order duplicates, and the plain
// install, remove, search, and status forms for each package manager.
func TestBaseSystemCommandsRank(t *testing.T) {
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
		{"assign a literal value to", "linux", "bash", "assign a literal value to a shell variable and print it", "name=\"John\"; echo \"$name\""},
		{"expand a brace list into", "linux", "bash", "expand a brace list into two words", "echo {A,B}.js"},
		{"expand a numeric brace range", "linux", "bash", "expand a numeric brace range", "echo {1..5}"},
		{"expand a zero padded numeric", "linux", "bash", "expand a zero-padded numeric brace range", "echo {01..10}"},
		{"substitute the output of a", "linux", "bash", "substitute the output of a command into a string", "echo \"$(pwd)\""},
		{"read a file into a", "linux", "bash", "read a file into a string without a subshell", "echo \"$(<file.txt)\""},
		{"read one element of a", "linux", "bash", "read one element of a bash array", "echo \"${arr[0]}\""},
		{"declare a bash associative array", "linux", "bash", "declare a bash associative array from a map literal", "declare -A map=([host]=localhost [port]=8080)"},
		{"use a c style counting", "linux", "bash", "use a c-style counting loop from zero to four", "for ((i=0; i<5; i++)); do echo \"$i\"; done"},
		{"loop over filenames safely including", "linux", "bash", "loop over filenames safely, including spaces", "find . -name '*.txt' -print0 | while IFS= read -r -d '' f; do echo \"$f\"; done"},
		{"branch on a string value", "linux", "bash", "branch on a string value with case", "case \"$x\" in start) echo go;; stop) echo halt;; *) echo unknown;; esac"},
		{"run a cleanup command with", "linux", "bash", "run a cleanup command with an EXIT trap", "trap 'echo cleanup' EXIT"},
		{"restore the terminal cursor when", "linux", "bash", "restore the terminal cursor when a script exits", "trap 'printf \"\\033[?25h\"' EXIT"},
		{"read all lines of a", "linux", "bash", "read all lines of a file into an array", "mapfile -t lines <file"},
		{"prompt for a line without", "linux", "bash", "prompt for a line without backslash processing", "read -r -p \"Name: \" name"},
		{"chain git commit and git", "linux", "bash", "chain git commit and git push so push runs only after a successful commit", "git commit && git push"},
		{"print an error message when", "linux", "bash", "print an error message when git commit exits non-zero", "git commit || echo \"failed\""},
		{"resume job 1 in the", "linux", "bash", "resume job 1 in the foreground", "fg %1"},
		{"resume job 1 in the 2", "linux", "bash", "resume job 1 in the background", "bg %1"},
		{"keep a command running after", "linux", "bash", "keep a command running after logout", "nohup ./server.sh &"},
		{"run a command once per", "linux", "bash", "run a command once per nul-separated item", "find . -print0 | xargs -0 -n1 cmd"},
		{"substitute each input item into", "linux", "bash", "substitute each input item into a command", "find . -print0 | xargs -0 -I{} echo {}"},
		{"start ssh agent and export", "linux", "bash", "start ssh-agent and export its environment", "eval \"$(ssh-agent -s)\""},
		{"list the ten most recent", "linux", "bash", "list the ten most recent history entries", "fc -l -10"},
		{"print red text with an", "linux", "bash", "print red text with an ansi escape", "printf '\\033[31mred\\033[0m\\n'"},
		{"use terminfo for portable terminal", "linux", "bash", "use terminfo for portable terminal colors", "tput setaf 1; echo red; tput sgr0"},
		{"match a fish string against", "linux", "fish", "match a fish string against a regular expression", "string match -r 'foo' $var"},
		{"recursively match files in zsh", "linux", "zsh", "recursively match files in zsh", "ls **/*.js"},
		{"list the three most recently", "linux", "zsh", "list the three most recently modified files in zsh", "ls *(om[1,3])"},
		{"print the first colon separated", "linux", "bash", "print the first colon separated field from the password file", "awk -F: '{print $1}' /etc/passwd"},
		{"edit files in place with", "linux", "bash", "edit files in place with an extended regular expression", "sed -E 's/(foo|bar)/baz/g' file.txt"},
		{"edit files in place and", "linux", "bash", "edit files in place and keep a backup", "sed -i.bak 's/foo/bar/g' file.txt"},
		{"edit files in place with 2", "osx", "bash", "edit files in place with the macos and bsd sed syntax", "sed -i '' 's/foo/bar/g' file.txt"},
		{"search a directory tree with", "linux", "bash", "search a directory tree with line numbers and skip binary files", "grep -RIn --exclude-dir=.git 'pattern' ."},
		{"show the configured apt sources", "linux", "bash", "show the configured apt sources", "grep -rhE '^deb(-src)? |^URIs:' /etc/apt/sources.list /etc/apt/sources.list.d/"},
		{"match either of two alternatives", "linux", "bash", "match either of two alternatives with grep extended regex", "grep -E \"foo|oof\" bar.txt"},
		{"sort a csv by its", "linux", "bash", "sort a csv by its second field numerically", "sort -t, -k2 -n file.csv"},
		{"print the second comma separated", "linux", "bash", "print the second comma-separated field", "cut -d, -f2 file.csv"},
		{"split repeated spaces into one", "linux", "bash", "split repeated spaces into one word per line", "tr -s ' ' '\\n'"},
		{"follow a log through bat", "linux", "bash", "follow a log through bat", "tail -f app.log | bat --paging=never -l log"},
		{"follow a log file and", "linux", "bash", "follow a log file and show context around matches", "tail -f server.log | grep -iC 5 error"},
		{"substitute each input line into", "linux", "bash", "substitute each input line into a command with xargs", "xargs -I{} echo {}"},
		{"find todo comments in rust", "linux", "bash", "find todo comments in rust source with ripgrep and xargs", "find src tests -name '*.rs' -print0 | xargs -0 rg -H -n TODO"},
		{"find todo comments in rust 2", "linux", "bash", "find todo comments in rust source with ripgrep and find exec", "find src tests -name '*.rs' -exec rg -H -n TODO {} +"},
		{"find typescript files while excluding", "linux", "bash", "find typescript files while excluding node_modules", "find . -name '*.ts' -not -path '*/node_modules/*'"},
		{"open a file in less", "linux", "bash", "open a file in less without wrapping long lines", "less -S {{path}}"},
		{"move a file and prompt", "linux", "bash", "move a file and prompt before overwriting", "mv -i old new"},
		{"force remove a directory and", "linux", "bash", "force remove a directory and its contents", "rm -rf {{path}}"},
		{"extract files matching a pattern", "linux", "bash", "extract files matching a pattern from a tar archive", "tar -xf {{archive}} --wildcards '{{pattern}}'"},
		{"add a file to an", "linux", "bash", "add a file to an existing tar archive with tar -r", "tar -rf archive.tar -C /target file.txt"},
		{"mount a device read only", "linux", "bash", "mount a device read-only", "mount -o ro {{device}} {{mountpoint}}"},
		{"set read and execute for", "linux", "bash", "set read and execute for everyone and write for the owner", "chmod 755 {{path}}"},
		{"rename files with a perl", "linux", "bash", "rename files with a perl substitution", "rename 's/old/new/' *.txt"},
		{"replace a file extension with", "linux", "bash", "replace a file extension with rename", "rename -s {{old_ext}} {{new_ext}} {{files}}"},
		{"rename files with a regex", "linux", "bash", "rename files with a regex substitution", "rename 's/hello/world/' *.txt"},
		{"show a custom process table", "linux", "bash", "show a custom process table with parent pids", "ps -eo pid,ppid,cmd"},
		{"ask a process to terminate", "linux", "bash", "ask a process to terminate cleanly", "kill -TERM {{pid}}"},
		{"restart a systemd unit", "linux", "bash", "restart a systemd unit", "systemctl restart {{unit}}"},
		{"enable a unit at boot", "linux", "bash", "enable a unit at boot with systemctl --now", "systemctl enable --now {{unit}}"},
		{"check the state of a", "linux", "bash", "check the state of a systemd user service without a pager", "systemctl --user status {{service}} --no-pager"},
		{"enable a systemd user service", "linux", "bash", "enable a systemd user service immediately with --now", "systemctl --user enable --now {{service}}"},
		{"list user services with systemctl", "linux", "bash", "list user services with systemctl", "systemctl --user list-units --type=service"},
		{"show recent journalctl logs for", "linux", "bash", "show recent journalctl logs for a systemd unit without a pager", "journalctl -u {{service}} -n 20 --no-pager"},
		{"read the last twenty user", "linux", "bash", "read the last twenty user unit journal lines", "journalctl --user -u {{service}} -n 20"},
		{"verify a systemd calendar schedule", "linux", "bash", "verify a systemd calendar schedule", "systemd-analyze calendar 'Mon..Fri 09:00:00'"},
		{"wait for an android device", "linux", "bash", "wait for an android device with a timeout", "timeout 30 adb wait-for-device"},
		{"download a url quietly and", "linux", "bash", "download a url quietly and fail on http errors", "curl -fsSL {{url}} -o {{path}}"},
		{"send http basic authentication with", "linux", "bash", "send http basic authentication with a username and password", "curl -u {{user}}:{{password}} {{url}}"},
		{"send a request through an", "linux", "bash", "send a request through an http proxy", "curl -x {{proxy}} {{url}}"},
		{"download a file with curl", "linux", "bash", "download a file with curl retries", "curl -fL --retry 3 -O https://example.com/file.tar.gz"},
		{"upload a file with curl", "linux", "bash", "upload a file with curl form fields", "curl -F name=Ada -F avatar=@photo.jpg https://example.com/upload"},
		{"follow redirects and save the", "linux", "bash", "follow redirects and save the response body", "curl -fL -o page.html https://example.com"},
		{"mirror a site with permissions", "linux", "bash", "mirror a site with permissions, links, and converted pages", "wget -m -k -p -np https://example.com/"},
		{"send a post request with", "linux", "bash", "send a post request with wget", "wget --header='Content-Type: application/json' --post-data='{\"name\":\"Ada\"}' https://api.example.com/users"},
		{"jump through a bastion host", "linux", "bash", "jump through a bastion host with ssh", "ssh -J bastion internal"},
		{"check whether ssh supports ml", "linux", "bash", "check whether ssh supports ml-dsa keys", "ssh -Q key | grep -i mldsa"},
		{"copy a file through an", "linux", "bash", "copy a file through an ssh jump host", "scp -J jump.example.com file.txt user@host:/path"},
		{"copy a file over a", "linux", "bash", "copy a file over a non-default ssh port", "scp -P 2222 file.txt user@host:/path"},
		{"mirror a directory to a", "linux", "bash", "mirror a directory to a remote host and delete extraneous files", "rsync -avz --delete src/ host:/dest/"},
		{"preview rsync deletions with a", "linux", "bash", "preview rsync deletions with a dry run", "rsync -avn --delete src/ dest/"},
		{"prune extraneous files when the", "linux", "bash", "prune extraneous files when the rsync source ends with a slash", "rsync -a --delete src/ dest/"},
		{"prune extraneous files when the 2", "linux", "bash", "prune extraneous files when the rsync source has no trailing slash", "rsync -a --delete src dest/"},
		{"create an ecdsa p384 ssh", "linux", "bash", "create an ecdsa p384 ssh key with ssh-keygen", "ssh-keygen -t ecdsa -b 384 -C 'me@laptop'"},
		{"generate a hybrid mldsa ssh", "linux", "bash", "generate a hybrid mldsa ssh key with ssh-keygen", "ssh-keygen -t mldsa44-ed25519 -C 'me@laptop'"},
		{"add a private key to", "linux", "bash", "add a private key to the ssh agent", "ssh-add {{path}}"},
		{"find ssh agent keys that", "linux", "bash", "find ssh agent keys that need post quantum replacement", "ssh-add -L | grep -E '^[^ ]*(nistp256|25519)' | grep -vE '^[^ ]*ml-?dsa'"},
		{"undo a dnf package transaction", "linux", "bash", "undo a dnf package transaction", "sudo dnf history undo {{id}}"},
		{"list enabled dnf repositories", "linux", "bash", "list enabled dnf repositories", "dnf repolist"},
		{"disable a dnf repository with", "linux", "bash", "disable a dnf repository with config-manager", "dnf config-manager --set-disabled {{repo}}"},
		{"show the dependencies of a", "linux", "bash", "show the dependencies of a dnf package", "sudo dnf repoquery --requires {{package}}"},
		{"enable a dnf repository with", "linux", "bash", "enable a dnf repository with config-manager", "dnf config-manager --set-enabled {{repo}}"},
		{"install a package on older", "linux", "bash", "install a package on older rhel systems", "yum install {{package}}"},
		{"remove a package on older", "linux", "bash", "remove a package on older rhel systems", "yum remove {{package}}"},
		{"update packages on older rhel", "linux", "bash", "update packages on older rhel systems", "yum update"},
		{"download a yum package without", "linux", "bash", "download a yum package without installing it", "yum install --downloadonly --downloaddir={{directory}} {{package}}"},
		{"apply only critical security updates", "linux", "bash", "apply only critical security updates with yum", "yum update --security --sec-severity=Critical"},
		{"apply all security updates with", "linux", "bash", "apply all security updates with yum", "yum update --security"},
		{"remove an apt package but", "linux", "bash", "remove an apt package but keep its configuration", "apt remove {{package}}"},
		{"show apt package metadata", "linux", "bash", "show apt package metadata", "apt show {{package}}"},
		{"upgrade apt packages and allow", "linux", "bash", "upgrade apt packages and allow dependency removals", "apt full-upgrade"},
		{"install a package from a", "linux", "bash", "install a package from a preferred apt release", "sudo apt -t {{suite}} install {{package}}"},
		{"list upgradeable apt packages", "linux", "bash", "list upgradeable apt packages", "apt list --upgradeable"},
		{"clean old apt package files", "linux", "bash", "clean old apt package files with autoclean", "sudo apt autoclean"},
		{"show reverse dependencies for an", "linux", "bash", "show reverse dependencies for an apt package", "apt-cache rdepends {{package}}"},
		{"list available versions of an", "linux", "bash", "list available versions of an apt package with madison", "apt-cache madison {{package}}"},
		{"show what an apt package", "linux", "bash", "show what an apt package depends on with apt-cache", "apt-cache depends {{package}}"},
		{"mark an apt package as", "linux", "bash", "mark an apt package as manually installed", "sudo apt-mark manual {{package}}"},
		{"install a local deb file", "linux", "bash", "install a local .deb file with dpkg", "dpkg -i {{package_file}}"},
		{"list files installed by a", "linux", "bash", "list files installed by a debian package", "dpkg -L {{package}}"},
		{"find the debian package that", "linux", "bash", "find the debian package that owns a file path", "dpkg -S {{path}}"},
		{"finish interrupted dpkg configuration", "linux", "bash", "finish interrupted dpkg configuration", "sudo dpkg --configure -a"},
		{"show the installed version of", "linux", "bash", "show the installed version of a package with dpkg-query", "dpkg-query -W {{package}}"},
		{"print only the version field", "linux", "bash", "print only the version field with a dpkg-query showformat", "dpkg-query --showformat='${Version}\\n' --show {{package}}"},
		{"install an arch package", "linux", "bash", "install an arch package", "pacman -S {{package}}"},
		{"remove an arch package and", "linux", "bash", "remove an arch package and unneeded dependencies", "pacman -Rns {{package}}"},
		{"search installed arch packages", "linux", "bash", "search installed arch packages", "pacman -Qs {{pattern}}"},
		{"list files owned by an", "linux", "bash", "list files owned by an arch package", "pacman -Ql {{package}}"},
		{"install a dnf5 package while", "linux", "bash", "install a dnf5 package while disabling a repository", "dnf5 --disable-repo={{repo}} install {{package}}"},
		{"download a dnf5 package without", "linux", "bash", "download a dnf5 package without installing it", "dnf5 install --downloadonly {{package}}"},
		{"install an apt package non", "linux", "bash", "install an apt package non-interactively with -y", "sudo apt-get install -y {{package}}"},
		{"simulate apt get autoremove to", "linux", "bash", "simulate apt-get autoremove to preview removals", "apt-get -s autoremove"},
		{"check apt dependencies for problems", "linux", "bash", "check apt dependencies for problems", "sudo apt-get check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := search.New(&index.Index{Entries: entries}, nil, tt.platform, tt.shell)
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) top = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
