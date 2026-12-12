//go:build windows

package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

const powershellCommand = `$OutputEncoding = [System.Text.Encoding]::UTF8; [Console]::OutputEncoding = [System.Text.Encoding]::UTF8; Get-Command -CommandType Cmdlet,Alias,Function | ForEach-Object { $_.Name }`

var shellCommands struct {
	sync.Once
	names []string
}

// scanShellCommands adds commands that are not represented by files on PATH.
// PowerShell is started once with profiles disabled; cmd built-ins are static
// because they are part of cmd.exe rather than the current process PATH. The
// inventory is cached because starting PowerShell is relatively expensive.
func scanShellCommands(set *Set) {
	shellCommands.Do(func() {
		discovered := Set{
			names:           make(map[string]struct{}),
			caseInsensitive: true,
			enabled:         true,
		}
		scanPowerShellCommands(&discovered)
		for _, name := range windowsCmdBuiltins {
			discovered.add(name)
		}
		shellCommands.names = make([]string, 0, len(discovered.names))
		for name := range discovered.names {
			shellCommands.names = append(shellCommands.names, name)
		}
	})
	for _, name := range shellCommands.names {
		set.add(name)
	}
}

func scanPowerShellCommands(set *Set) {
	for _, name := range []string{"powershell.exe", "pwsh.exe"} {
		path := powerShellPath(name)
		if path == "" {
			continue
		}
		output, err := exec.Command(
			path,
			"-NoLogo",
			"-NoProfile",
			"-NonInteractive",
			"-Command",
			powershellCommand,
		).Output()
		if err != nil {
			continue
		}
		addCommandOutput(set, string(output))
		return
	}
}

func powerShellPath(name string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	if strings.EqualFold(name, "powershell.exe") {
		if root := os.Getenv("SystemRoot"); root != "" {
			path := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", name)
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}
	return ""
}

var windowsCmdBuiltins = []string{
	"assoc", "break", "call", "cd", "chcp", "chdir", "cls", "cmd",
	"color", "copy", "date", "del", "dir", "dpath", "echo", "endlocal",
	"erase", "exit", "for", "ftype", "goto", "help", "if", "md",
	"mkdir", "mklink", "move", "path", "pause", "popd", "prompt",
	"pushd", "rd", "recover", "rem", "ren", "rename", "replace", "rmdir",
	"set", "setlocal", "shift", "start", "subst", "time", "title", "type",
	"ver", "verify", "vol",
}
