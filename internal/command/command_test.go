package command

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/chapmanjacobd/how/internal/index"
)

func TestScanPathFindsExecutableCommands(t *testing.T) {
	setTestPATHEXT(t)
	dir := t.TempDir()
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	for _, name := range []string{"available", "also-available"} {
		path := filepath.Join(dir, name+extension)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "not-executable"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	installed := ScanPath(dir + string(os.PathListSeparator) + filepath.Join(dir, "missing"))
	if !installed.Available("available --flag") {
		t.Error("Available() = false for an executable on PATH")
	}
	if !installed.Available("FOO=bar also-available") {
		t.Error("Available() = false for an executable after an environment assignment")
	}
	if installed.Available("not-executable") {
		t.Error("Available() = true for a non-executable file")
	}
	if installed.Available("missing") {
		t.Error("Available() = true for a command absent from PATH")
	}
}

func TestFilterAvailableChecksCommandAfterLaunchWrappers(t *testing.T) {
	setTestPATHEXT(t)
	dir := t.TempDir()
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	for _, name := range []string{"sudo", "doas", "setsid", "available"} {
		path := filepath.Join(dir, name+extension)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	installed := ScanPath(dir)
	entries := []index.Entry{
		{Title: "available", Command: "sudo available"},
		{Title: "available with options", Command: "sudo -u root available"},
		{Title: "available after doas", Command: "doas available"},
		{Title: "bare sudo", Command: "sudo"},
		{Title: "bare doas", Command: "doas"},
		{Title: "bare setsid", Command: "setsid"},
		{Title: "missing", Command: "sudo missing"},
		{Title: "missing apparmor command", Command: "sudo aa-status"},
		{Title: "missing after setsid", Command: "setsid aa-status"},
	}
	filtered := FilterAvailable(entries, installed)
	if len(filtered) != 6 {
		t.Fatalf("FilterAvailable() kept %d entries, want 6: %+v", len(filtered), filtered)
	}
	for _, entry := range filtered {
		switch entry.Command {
		case "sudo available", "sudo -u root available", "doas available", "sudo", "doas", "setsid":
		default:
			t.Errorf("FilterAvailable() kept %q, want only available commands", entry.Command)
		}
	}
}

func TestFilterAvailableChecksNestedShellCommands(t *testing.T) {
	setTestPATHEXT(t)
	dir := t.TempDir()
	for _, name := range []string{"cat", "rm", "sudo"} {
		path := testExecutablePath(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	entries := []index.Entry{
		{
			Title:   "apparmor",
			Command: "export _PROFILE_='usr.bin.firefox' sudo $(rm /etc/apparmor.d/disable/$_PROFILE_ ; cat /etc/apparmor.d/$_PROFILE_ | apparmor_parser -a )",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/apparmor",
		},
		{
			Title:   "apparmor",
			Command: "cat /etc/profile | apparmor_parser -a",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/apparmor",
		},
	}
	if filtered := FilterAvailable(entries, ScanPath(dir)); len(filtered) != 0 {
		t.Errorf("FilterAvailable() = %+v, want no entries without apparmor_parser", filtered)
	}

	path := testExecutablePath(dir, "apparmor_parser")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	filtered := FilterAvailable(entries, ScanPath(dir))
	if len(filtered) != 2 {
		t.Errorf("FilterAvailable() = %+v, want both runnable nested commands", filtered)
	}
}

func TestFilterAvailableUsesCheatFallbackIdentity(t *testing.T) {
	setTestPATHEXT(t)
	dir := t.TempDir()
	for _, name := range []string{"vim", "mvn"} {
		path := testExecutablePath(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	installed := ScanPath(dir)
	entries := []index.Entry{
		{
			Title:    "vim-fzf",
			Command:  ":Files [PATH] Files",
			Keywords: []string{"vim", "vim-plugins"},
			Source:   "https://github.com/cheat/cheatsheets/blob/master/vim-plugins/vim-fzf",
		},
		{
			Title:   "maven",
			Command: "mvn -Dartifact={{artifact}}",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/maven",
		},
		{
			Title:   "apparmor",
			Command: "sudo aa-status",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/apparmor",
		},
	}
	filtered := FilterAvailable(entries, installed)
	if len(filtered) != 2 {
		t.Fatalf("FilterAvailable() kept %d entries, want 2: %+v", len(filtered), filtered)
	}
	for _, entry := range filtered {
		if entry.Title == "apparmor" {
			t.Errorf("FilterAvailable() kept unavailable page %q", entry.Title)
		}
	}
}

func TestAvailableIncludesShellBuiltinsAndDirectPaths(t *testing.T) {
	setTestPATHEXT(t)
	dir := t.TempDir()
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	path := filepath.Join(dir, "direct-command"+extension)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	installed := ScanPath("")
	if !installed.Available("cd /tmp") {
		t.Error("Available() = false for a shell builtin")
	}
	if !installed.Available(path + " --flag") {
		t.Error("Available() = false for an executable direct path")
	}
	if installed.Available("{{command}} --flag") {
		t.Error("Available() = true for a placeholder command")
	}
}

func setTestPATHEXT(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	}
}

func testExecutablePath(dir, name string) string {
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	return filepath.Join(dir, name+extension)
}

func TestAddCommandOutput(t *testing.T) {
	installed := ScanPath("")
	addCommandOutput(&installed, "\ufeffGet-ChildItem\r\n  gci \n\n")

	for _, name := range []string{"Get-ChildItem", "gci"} {
		if !installed.Available(name) {
			t.Errorf("Available(%q) = false after parsing command output", name)
		}
	}
}
