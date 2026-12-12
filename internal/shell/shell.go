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
		if opts.Pick {
			return strings.Replace(cmd, "local how_pick = false", "local how_pick = true", 1), nil
		}
		return cmd, nil
	default:
		return "", fmt.Errorf("unsupported shell %q; supported shells are zsh, bash, fish, powershell and cmd (with Clink)", name)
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
# PSReadLine is optional. If it is unavailable this block is skipped; use
# how directly or install PSReadLine to enable the Ctrl+G widget.
if (Get-Command Set-PSReadLineKeyHandler -ErrorAction SilentlyContinue) {
    Set-PSReadLineKeyHandler -Chord 'Ctrl+g' -ScriptBlock {
        $line = ''
        $cursor = 0
        [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
        if ([string]::IsNullOrWhiteSpace($line)) {
            return
        }
        if (Get-Command fzf -ErrorAction SilentlyContinue) {
            $result = @(& how -n 5 --no-description -- $line | fzf --height 40% --reverse --no-multi)
        } else {
            $result = @(& how --no-description -- $line)
        }
        if ($LASTEXITCODE -ne 0 -or $result.Count -eq 0) {
            return
        }
        $result = $result -join [Environment]::NewLine
        if ([string]::IsNullOrWhiteSpace($result)) {
            return
        }
        [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $line.Length, $result)
    }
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
# PSReadLine is optional. If it is unavailable this block is skipped; use
# how directly or install PSReadLine to enable the Ctrl+G widget.
if (Get-Command Set-PSReadLineKeyHandler -ErrorAction SilentlyContinue) {
    Set-PSReadLineKeyHandler -Chord 'Ctrl+g' -ScriptBlock {
        $line = ''
        $cursor = 0
        [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
        if ([string]::IsNullOrWhiteSpace($line)) {
            return
        }
        $result = @(& how --no-description -- $line)
        if ($LASTEXITCODE -ne 0 -or $result.Count -eq 0) {
            return
        }
        $result = $result -join [Environment]::NewLine
        if ([string]::IsNullOrWhiteSpace($result)) {
            return
        }
        [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $line.Length, $result)
    }
}
`

const cmd = `-- how cmd.exe integration for Clink.
-- Stock cmd.exe cannot replace its input buffer.  Clink provides the
-- programmable Readline buffer used below.
--
-- Save this output as %LocalAppData%\clink\how.lua, then reload Clink with
-- Ctrl-X Ctrl-R (or start a new Clink-enabled cmd.exe session).
-- Requires Clink 1.1.20 or newer.  Press Ctrl-G after typing a description.
local how_pick = false

local function _how_cmd_quote(value)
    if value == "" then
        return '""'
    end

    -- cmd expands % and (when delayed expansion is enabled) ! even inside
    -- double quotes.  Close the quote around those characters and protect
    -- them with a caret.  Backslashes are doubled for the Windows argv
    -- parser, including the run before the closing quote.
    local out = {'"'}
    local slashes = 0
    for i = 1, #value do
        local ch = value:sub(i, i)
        if ch == "\\" then
            slashes = slashes + 1
        elseif ch == '"' then
            out[#out + 1] = string.rep("\\", slashes * 2 + 1)
            out[#out + 1] = '^"'
            slashes = 0
        elseif ch == "%" or ch == "!" then
            out[#out + 1] = string.rep("\\", slashes * 2)
            out[#out + 1] = '"' .. '^' .. ch .. '"'
            slashes = 0
        else
            out[#out + 1] = string.rep("\\", slashes)
            out[#out + 1] = ch
            slashes = 0
        end
    end
    out[#out + 1] = string.rep("\\", slashes * 2)
    out[#out + 1] = '"'
    return table.concat(out)
end

local function _how_fzf_available()
    local handle = io.popen("where fzf 2>nul")
    if not handle then
        return false
    end
    local path = handle:read("*a")
    handle:close()
    return path ~= nil and path:match("%S") ~= nil
end

local function _how_query(query)
    local quoted = _how_cmd_quote(query)
    local command
    if how_pick and _how_fzf_available() then
        command = "how -n 5 --no-description -- " .. quoted ..
            " | fzf --height 40% --reverse --no-multi 2>nul"
    else
        command = "how --no-description -- " .. quoted .. " 2>nul"
    end
    local handle = io.popen(command)
    if not handle then
        return nil
    end
    local result = handle:read("*a")
    handle:close()
    if not result then
        return nil
    end
    result = result:gsub("[\r\n]+$", "")
    if result == "" then
        return nil
    end
    return result
end

function _how_widget(rl_buffer)
    local query = rl_buffer:getbuffer()
    if not query:match("%S") then
        return
    end
    local result = _how_query(query)
    if not result then
        return
    end
    rl_buffer:beginundogroup()
    rl_buffer:remove(1, rl_buffer:getlength() + 1)
    rl_buffer:insert(result)
    rl_buffer:setcursor(rl_buffer:getlength() + 1)
    rl_buffer:endundogroup()
    rl_buffer:refreshline()
end

rl.describemacro([["luafunc:_how_widget"]], "Replace the cmd line with how's best match")
rl.setbinding([["\C-g"]], [["luafunc:_how_widget"]])
`
