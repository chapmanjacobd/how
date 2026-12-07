// Package shell emits shell integration scripts and identifies the active
// shell family.
package shell

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// Detect returns a shell name with an integration script. Windows does not
// set $SHELL, so the parent process, PSModulePath, and ComSpec are used.
func Detect() string {
	name := detect(runtime.GOOS, os.Getenv("SHELL"), parentShellName(), os.Getenv("PSModulePath"), os.Getenv("ComSpec"))
	switch name {
	case "zsh", "bash", "fish", "powershell", "cmd":
		return name
	}
	if runtime.GOOS == "windows" {
		return "powershell"
	}
	return "zsh"
}

// DetectFamily returns the shell family used to filter shell-specific
// recipes. Unknown shells are treated as POSIX rather than as zsh.
func DetectFamily() string {
	family := detect(runtime.GOOS, os.Getenv("SHELL"), parentShellName(), os.Getenv("PSModulePath"), os.Getenv("ComSpec"))
	if family == "zsh" || family == "bash" || family == "fish" || family == "nushell" ||
		family == "elvish" || family == "xonsh" || family == "murex" ||
		family == "powershell" || family == "cmd" {
		return family
	}
	return "posix"
}

// detect returns a canonical shell name. An explicit $SHELL wins so a user
// running how from Git Bash or WSL keeps POSIX recipes. On Windows the parent
// process distinguishes PowerShell from cmd even when PSModulePath is set
// system-wide.
func detect(goos, shellPath, parent, psModulePath, comSpec string) string {
	if name := canonical(shellPath); name != "" {
		return name
	}
	if goos == "windows" {
		if name := canonical(parent); name != "" {
			return name
		}
		if strings.TrimSpace(psModulePath) != "" {
			return "powershell"
		}
		if canonical(comSpec) == "cmd" {
			return "cmd"
		}
		return "powershell"
	}
	return "posix"
}

// canonical maps a shell path or executable name to the family used by recipe
// filters and integration scripts.
func canonical(name string) string {
	switch baseName(name) {
	case "zsh":
		return "zsh"
	case "bash":
		return "bash"
	case "fish":
		return "fish"
	case "nu", "nushell":
		return "nushell"
	case "elvish":
		return "elvish"
	case "xonsh":
		return "xonsh"
	case "murex":
		return "murex"
	case "pwsh", "powershell", "ps1":
		return "powershell"
	case "cmd":
		return "cmd"
	case "sh", "dash", "ash", "ksh", "mksh", "tcsh", "csh":
		return "posix"
	default:
		return ""
	}
}

// baseName returns the executable name without its extension, accepting both
// POSIX and Windows separators so detection is testable on any platform.
func baseName(path string) string {
	path = strings.TrimRight(path, `/\`)
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		path = path[i+1:]
	}
	path = strings.ToLower(strings.TrimSpace(path))
	path = strings.TrimSuffix(path, ".exe")
	return path
}

// Options controls the generated integration script.
type Options struct {
	// Pick lets the widget choose from the top results with fzf instead of
	// inserting the best match directly.
	Pick bool
}

// Script returns the integration snippet for name.
func Script(name string) (string, error) {
	return ScriptWithOptions(name, Options{})
}

// ScriptWithOptions returns the integration snippet for name.
func ScriptWithOptions(name string, opts Options) (string, error) {
	switch strings.ToLower(name) {
	case "", "auto":
		name = Detect()
	case "sh":
		name = "bash"
	case "pwsh", "ps1":
		name = "powershell"
	case "cmd.exe":
		name = "cmd"
	}

	switch strings.ToLower(name) {
	case "zsh":
		if opts.Pick {
			return zshPick, nil
		}
		return zsh, nil
	case "bash":
		if opts.Pick {
			return bashPick, nil
		}
		return bash, nil
	case "fish":
		if opts.Pick {
			return fishPick, nil
		}
		return fish, nil
	case "powershell":
		if opts.Pick {
			return powershellPick, nil
		}
		return powershell, nil
	case "cmd":
		return "", fmt.Errorf("cmd.exe has no how widget; use PowerShell or Git Bash")
	default:
		return "", fmt.Errorf("unsupported shell %q; supported shells are zsh, bash, fish and powershell", name)
	}
}

const zsh = `# Add to ~/.zshrc.
_how_widget() {
  local query="$BUFFER"
  [[ -z "$query" ]] && return
  local result
  result=$(command how --no-description -- "$query") || { zle -M "how: no command found"; return }
  BUFFER="$result"
  CURSOR=${#BUFFER}
  zle reset-prompt
}
zle -N _how_widget
bindkey '^G' _how_widget
`

const bash = `# Add to ~/.bashrc.
_how_widget() {
  local query="$READLINE_LINE"
  [[ -z "$query" ]] && return
  local result
  result=$(command how --no-description -- "$query") || { printf 'how: no command found\n'; return; }
  READLINE_LINE="$result"
  READLINE_POINT=${#READLINE_LINE}
}
bind -x '"\C-g": _how_widget'
`

const zshPick = `# Add to ~/.zshrc.
_how_widget() {
  local query="$BUFFER"
  [[ -z "$query" ]] && return
  local result
  if command -v fzf >/dev/null 2>&1; then
    result=$(command how -n 5 --no-description -- "$query" | fzf --height 40% --reverse --no-multi)
  else
    result=$(command how --no-description -- "$query")
  fi
  [[ -z "$result" ]] && return
  BUFFER="$result"
  CURSOR=${#BUFFER}
  zle reset-prompt
}
zle -N _how_widget
bindkey '^G' _how_widget
`

const bashPick = `# Add to ~/.bashrc.
_how_widget() {
  local query="$READLINE_LINE"
  [[ -z "$query" ]] && return
  local result
  if command -v fzf >/dev/null 2>&1; then
    result=$(command how -n 5 --no-description -- "$query" | fzf --height 40% --reverse --no-multi)
  else
    result=$(command how --no-description -- "$query")
  fi
  [[ -z "$result" ]] && return
  READLINE_LINE="$result"
  READLINE_POINT=${#READLINE_LINE}
}
bind -x '"\C-g": _how_widget'
`

const fishPick = `# Add to ~/.config/fish/config.fish.
function _how_widget
    set -l query (commandline)
    test -z "$query"; and return
    set -l result
    if command -q fzf
        set result (command how -n 5 --no-description -- "$query" | fzf --height 40% --reverse --no-multi)
    else
        set result (command how --no-description -- "$query")
    end
    test -z "$result"; and return
    commandline -r -- "$result"
    commandline -f end-of-line
end
bind \cg _how_widget
`

const powershellPick = `# Add to $PROFILE.
Set-PSReadLineKeyHandler -Chord 'Ctrl+g' -ScriptBlock {
    $line = ''
    $cursor = 0
    [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
    if ([string]::IsNullOrWhiteSpace($line)) {
        return
    }
    if (Get-Command fzf -ErrorAction SilentlyContinue) {
        $result = & how -n 5 --no-description -- $line | fzf --height 40% --reverse --no-multi
    } else {
        $result = & how --no-description -- $line
    }
    if ($LASTEXITCODE -ne 0 -or $null -eq $result) {
        return
    }
    $result = @($result) -join [Environment]::NewLine
    if ([string]::IsNullOrWhiteSpace($result)) {
        return
    }
    [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $line.Length, $result)
}
`

const fish = `# Add to ~/.config/fish/config.fish.
function _how_widget
    set -l query (commandline)
    test -z "$query"; and return
    set -l result (command how --no-description -- "$query")
    or return
    commandline -r -- "$result"
    commandline -f end-of-line
end
bind \cg _how_widget
`

const powershell = `# Add to $PROFILE.
Set-PSReadLineKeyHandler -Chord 'Ctrl+g' -ScriptBlock {
    $line = ''
    $cursor = 0
    [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
    if ([string]::IsNullOrWhiteSpace($line)) {
        return
    }
    $result = & how --no-description -- $line
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($result)) {
        return
    }
    [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $line.Length, $result)
}
`
