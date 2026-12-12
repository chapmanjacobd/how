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

func TestFilterAvailableUsesCheatPageTitle(t *testing.T) {
	setTestPATHEXT(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "available")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	installed := ScanPath(dir)
	entries := []index.Entry{
		{
			Title:   "apparmor",
			Command: "export _PROFILE_='usr.bin.firefox' sudo $(rm /etc/apparmor.d/disable/$_PROFILE_ ; cat /etc/apparmor.d/$_PROFILE_ | apparmor_parser -a )",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/apparmor",
		},
		{
			Title:   "available",
			Command: "0 - none (---)",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/available",
		},
		{
			Title:   "missing",
			Command: "export MISSING=1 sudo available",
			Source:  "https://github.com/cheat/cheatsheets/blob/master/missing",
		},
	}
	filtered := FilterAvailable(entries, installed)
	if len(filtered) != 1 || filtered[0].Title != "available" {
		t.Errorf("FilterAvailable() = %+v, want only the installed cheat page", filtered)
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

func TestAddCommandOutput(t *testing.T) {
	installed := ScanPath("")
	addCommandOutput(&installed, "\ufeffGet-ChildItem\r\n  gci \n\n")

	for _, name := range []string{"Get-ChildItem", "gci"} {
		if !installed.Available(name) {
			t.Errorf("Available(%q) = false after parsing command output", name)
		}
	}
}
