package command

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestScanPathFindsExecutableCommands(t *testing.T) {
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

func TestAvailableIncludesShellBuiltinsAndDirectPaths(t *testing.T) {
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
