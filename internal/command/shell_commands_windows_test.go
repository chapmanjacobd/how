//go:build windows

package command

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPathHonorsPATHEXT(t *testing.T) {
	t.Setenv("PATHEXT", ".CMD;.EXE")
	dir := t.TempDir()
	for _, name := range []string{"allowed.cmd", "allowed.exe", "blocked.bat"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	installed := ScanPath(dir)
	if !installed.Available("allowed") {
		t.Error("ScanPath().Available(allowed) = false")
	}
	if installed.Available("blocked") {
		t.Error("ScanPath().Available(blocked) = true for an extension absent from PATHEXT")
	}
}

func TestAvailableDirectPathUsesPATHEXT(t *testing.T) {
	t.Setenv("PATHEXT", ".EXE;.CMD")
	dir := t.TempDir()
	path := filepath.Join(dir, "tool.exe")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	installed := ScanPath("")
	if !installed.Available(filepath.Join(dir, "tool")) {
		t.Error("Available() = false for a direct path resolved through PATHEXT")
	}
}

func TestScanFindsWindowsShellCommands(t *testing.T) {
	installed := Scan()
	for _, name := range []string{
		"Get-ChildItem", // PowerShell cmdlet.
		"gci",           // PowerShell alias.
		"prompt",        // PowerShell function.
		"copy",          // cmd built-in.
	} {
		if !installed.Available(name) {
			t.Errorf("Scan().Available(%q) = false", name)
		}
	}
}
