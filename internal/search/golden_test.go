package search

import (
	"strings"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/recipes"
)

// TestRecipesHandleCommonRequests pins the command family returned for
// requests that used to lose to a close but wrong neighbour. The table covers
// both the recipe data and the ranking rules that disambiguate it.
func TestRecipesHandleCommonRequests(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")

	tests := []struct {
		query string
		want  string
	}{
		{"remove an empty directory", "rmdir {{path}}"},
		{"empty a directory", "find {{path}} -mindepth 1 -delete"},
		{"remove all files", "find {{path}} -mindepth 1 -delete"},
		{"deleting all files in a folder", "find {{path}} -mindepth 1 -delete"},
		{"delete everything in a folder", "find {{path}} -mindepth 1 -delete"},
		{"delete a user and their home directory", "sudo userdel -r {{user}}"},
		{"extract a tar.gz file", "tar xf {{path}}"},
		{"compress a folder", "tar czf {{destination}} {{path}}"},
		{"change file permissions", "chmod {{mode}} {{path}}"},
		{"format a disk", "sudo mkfs {{/dev/sdXY}}"},
		{"format a usb drive", "sudo mkfs.vfat {{/dev/sdX}}"},
		{"create a filesystem", "sudo mkfs {{/dev/sdXY}}"},
		{"find which files changed today", "find {{path}} -type f -mtime 0"},
		{"squash the last 3 commits", "git rebase -i HEAD~{{count}}"},
		{"rebase onto main", "git rebase {{branch}}"},
		{"scan a qr code", "zbarimg {{path}}"},
		{"generate a qr code", "qrencode -t ANSIUTF8 '{{pattern}}'"},
		{"measure how long a command takes", "time {{command}}"},
		{"undo a file change", "git restore {{path}}"},
		{"restore a deleted file", "git checkout {{commit}} -- {{path}}"},
		{"remove a git submodule", "git submodule deinit -f {{path}} && git rm -f {{path}}"},
		{"encrypt a file with a password", "gpg -c {{path}}"},
		{"delete all docker images", "docker rmi $(docker images -q)"},
		{"remove all docker containers", "docker rm -f $(docker ps -aq)"},
		{"stop all docker containers", "docker stop $(docker ps -q)"},
		{"delete all local branches", "git branch | grep -v '\\*' | xargs -r git branch -d"},
		{"see running processes", "ps aux"},
		{"change my shell", "chsh -s {{path/to/shell}}"},
		{"stash my changes", "git stash push"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			results := s.Search(tt.query, 1)
			if len(results) == 0 {
				t.Fatalf("Search(%q) returned no results", tt.query)
			}
			if got := results[0].Entry.Command; got != tt.want {
				t.Errorf("Search(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestRecipesRemoveDirectoryRecursively(t *testing.T) {
	entries, err := recipes.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")
	results := s.Search("remove a directory and everything in it", 1)
	if len(results) == 0 {
		t.Fatal("Search() returned no results")
	}
	command := results[0].Entry.Command
	if !strings.HasPrefix(command, "rm ") ||
		!(strings.Contains(command, " -r ") || strings.Contains(command, " --recursive ")) {
		t.Errorf("top = %q, want a recursive rm", command)
	}
}

func TestRmdirIsNotOfferedForNonEmptyRemoval(t *testing.T) {
	entries := []index.Entry{
		{Title: "rmdir", Description: "Remove an empty directory", Command: "rmdir {{path}}", Platform: "common"},
		{Title: "rm", Description: "Delete a directory and its contents", Command: "rm -r {{path}}", Platform: "common"},
		{Title: "find", Description: "Remove all files and directories inside a directory", Command: "find {{path}} -mindepth 1 -delete", Platform: "common"},
	}
	s := New(&index.Index{Entries: entries}, nil, "linux", "bash")
	results := s.Search("remove a directory and everything in it", 1)
	if len(results) == 0 {
		t.Fatal("Search() returned no results")
	}
	if results[0].Entry.Command != "rm -r {{path}}" {
		t.Errorf("top = %q, want the recursive remove", results[0].Entry.Command)
	}
}
