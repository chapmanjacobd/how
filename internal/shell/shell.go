// Package shell emits shell integration scripts.
package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Detect returns a supported shell name from $SHELL.
func Detect() string {
	base := filepath.Base(os.Getenv("SHELL"))
	switch base {
	case "zsh", "bash", "fish":
		return base
	default:
		return "zsh"
	}
}

// DetectFamily returns the shell family used to filter shell-specific
// recipes. Unknown shells are treated as POSIX rather than as zsh.
func DetectFamily() string {
	base := filepath.Base(os.Getenv("SHELL"))
	switch base {
	case "zsh", "bash", "fish":
		return base
	case "sh", "dash", "ash", "ksh", "mksh":
		return "posix"
	default:
		return "posix"
	}
}

// Script returns the integration snippet for name.
func Script(name string) (string, error) {
	switch strings.ToLower(name) {
	case "", "auto":
		name = Detect()
	case "sh":
		name = "bash"
	}

	switch strings.ToLower(name) {
	case "zsh":
		return zsh, nil
	case "bash":
		return bash, nil
	case "fish":
		return fish, nil
	default:
		return "", fmt.Errorf("unsupported shell %q; supported shells are zsh, bash and fish", name)
	}
}

const zsh = `# Add to ~/.zshrc.
_how_widget() {
  local query="$BUFFER"
  [[ -z "$query" ]] && return
  local result
  result=$(command how -- "$query") || { zle -M "how: no command found"; return }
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
  result=$(command how -- "$query") || return
  READLINE_LINE="$result"
  READLINE_POINT=${#READLINE_LINE}
}
bind -x '"\C-g": _how_widget'
`

const fish = `# Add to ~/.config/fish/config.fish.
function _how_widget
    set -l query (commandline)
    test -z "$query"; and return
    set -l result (command how -- "$query")
    or return
    commandline -r -- "$result"
    commandline -f end-of-line
end
bind \cg _how_widget
`
