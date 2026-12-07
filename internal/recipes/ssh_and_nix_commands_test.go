package recipes

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/search"
)

// TestSSHAndNixCommandsRank covers SSH key-and-port login, rsync remote-glob,
// Nix file listing, /etc/hosts parsing, and ffmpeg transcode recipes. Queries
// are written the way a reader would ask for the operation.
func TestSSHAndNixCommandsRank(t *testing.T) {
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
			name:     "ssh key and port login",
			platform: "linux",
			shell:    "bash",
			query:    "log in to a server with a private key on a non-standard port",
			want:     "ssh -i {{key}} -p {{port}} {{user}}@{{host}}",
		},
		{
			name:     "bounded ffmpeg transcode",
			platform: "linux",
			shell:    "bash",
			query:    "transcode a video to h264 and aac inside 1280x720 without upscaling",
			want:     "ffmpeg -hide_banner -i {{input}}",
		},
		{
			name:     "remote glob download",
			platform: "linux",
			shell:    "bash",
			query:    "download every file matching a remote glob with progress",
			want:     "rsync -avzPs '{{user}}@{{host}}:{{path}}/*' {{destination}}",
		},
		{
			name:     "remote glob over ssh port with key",
			platform: "linux",
			shell:    "bash",
			query:    "download a remote glob over a non-standard ssh port with a specific key",
			want:     "rsync -e 'ssh -p {{port}} -i {{key}}'",
		},
		{
			name:     "list ssh identity files",
			platform: "linux",
			shell:    "bash",
			query:    "list identity file candidates in .ssh skipping known_hosts and config",
			want:     "ls ~/.ssh | grep -v known_hosts | grep -v config",
		},
		{
			name:     "hostnames from etc hosts",
			platform: "linux",
			shell:    "bash",
			query:    "print the hostname column from /etc/hosts with awk",
			want:     "awk '!/^#/ && NF {print $2}' /etc/hosts",
		},
		{
			name:     "list nix files",
			platform: "linux",
			shell:    "bash",
			query:    "list the nix files in the current directory including hidden ones",
			want:     `ls -a | grep '\.nix$'`,
		},
		{
			name:     "offline nix shell",
			platform: "linux",
			shell:    "bash",
			query:    "start an offline nix shell from a local expression file",
			want:     "nix-shell {{nixfile}} --option substitute false",
		},
		{
			name:     "nix build callpackage",
			platform: "linux",
			shell:    "bash",
			query:    "build the package described by a local nix file with callpackage",
			want:     "nix-build -E 'with import <nixpkgs> {} ; callPackage ./{{nixfile}} {}'",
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
