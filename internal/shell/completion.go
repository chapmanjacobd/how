package shell

import (
	"fmt"
	"strings"
)

// Completion returns a completion script for how's own commands and flags.
func Completion(name string) (string, error) {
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
		return zshCompletion, nil
	case "bash":
		return bashCompletion, nil
	case "fish":
		return fishCompletion, nil
	case "powershell":
		return powershellCompletion, nil
	case "cmd":
		return cmdCompletion, nil
	default:
		return "", fmt.Errorf("unsupported shell %q; supported shells are zsh, bash, fish, powershell and cmd (with Clink)", name)
	}
}

const zshCompletion = `#compdef how
_how() {
  local -a values
  case $words[2] in
    init)
      values=(zsh bash fish powershell --pick)
      ;;
    model)
      values=(--list --force)
      ;;
    index)
      values=(--rebuild --tldr --cheat)
      ;;
    random)
      values=(-n --results --json --table --explain --no-description -v --verbose --platform --shell --display-server)
      ;;
    explain)
      values=(--brief --json --help)
      ;;
    gallery)
      values=(--all --query --no-color --platform --shell --display-server)
      ;;
    --platform)
      values=(auto common linux osx windows android freebsd netbsd openbsd sunos)
      ;;
    --shell)
      values=(auto common posix bash zsh fish nushell elvish xonsh murex powershell cmd)
      ;;
    --display-server)
      values=(auto common x11 wayland windows macos)
      ;;
    *)
      values=(help init model index random gallery explain doctor version completions --help --version -n --results --json --table --explain --explain -v --verbose --lexical --no-description --platform --shell --display-server)
      ;;
  esac
  _describe 'value' values
}
compdef _how how
`

const bashCompletion = `_how_completions() {
  local cur prev
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  case "$prev" in
    --platform) COMPREPLY=( $(compgen -W "auto common linux osx windows android freebsd netbsd openbsd sunos" -- "$cur") ); return ;;
    --shell) COMPREPLY=( $(compgen -W "auto common posix bash zsh fish nushell elvish xonsh murex powershell cmd" -- "$cur") ); return ;;
    --display-server) COMPREPLY=( $(compgen -W "auto common x11 wayland windows macos" -- "$cur") ); return ;;
    init) COMPREPLY=( $(compgen -W "zsh bash fish powershell --pick" -- "$cur") ); return ;;
    model) COMPREPLY=( $(compgen -W "--list --force" -- "$cur") ); return ;;
    index) COMPREPLY=( $(compgen -W "--rebuild --tldr --cheat" -- "$cur") ); return ;;
    random) COMPREPLY=( $(compgen -W "-n --results --json --table --explain --no-description -v --verbose --platform --shell --display-server" -- "$cur") ); return ;;
    explain) COMPREPLY=( $(compgen -W "--brief --json --help" -- "$cur") ); return ;;
    gallery) COMPREPLY=( $(compgen -W "--all --query --no-color --platform --shell --display-server" -- "$cur") ); return ;;
  esac
  if [[ "$cur" == -* ]]; then
    COMPREPLY=( $(compgen -W "--help --version -n --results --json --table --explain --explain -v --verbose --lexical --no-description --platform --shell --display-server" -- "$cur") )
  else
    COMPREPLY=( $(compgen -W "help init model index random gallery doctor version completions" -- "$cur") )
  fi
}
complete -F _how_completions how
`

const fishCompletion = `complete -c how -f
complete -c how -n '__fish_use_subcommand' -a 'help init model index random gallery explain doctor version completions'
complete -c how -n '__fish_seen_subcommand_from init' -a 'zsh bash fish powershell'
complete -c how -n '__fish_seen_subcommand_from model' -l list -d 'List built-in models'
complete -c how -n '__fish_seen_subcommand_from model' -l force -d 'Download again'
complete -c how -n '__fish_seen_subcommand_from index' -l rebuild -d 'Rebuild the index'
complete -c how -n '__fish_seen_subcommand_from index' -l tldr -r -d 'Local tldr checkout'
complete -c how -n '__fish_seen_subcommand_from index' -l cheat -r -d 'Local cheat checkout'
complete -c how -n '__fish_seen_subcommand_from gallery' -l all -d 'Show commands whose program is not installed'
complete -c how -n '__fish_seen_subcommand_from gallery' -l query -r -d 'Initial search filter'
complete -c how -n '__fish_seen_subcommand_from gallery' -l no-color -d 'Disable color'
complete -c how -n '__fish_seen_subcommand_from explain' -l brief -d 'Only print the first sentence'
complete -c how -n '__fish_seen_subcommand_from explain' -l json -d 'Print JSON'
complete -c how -l json -d 'Print JSON'
complete -c how -l table -d 'Print a table with description and command'
complete -c how -l explain -d 'Show the matched entry and score'
complete -c how -l explain -d 'Explain flags in matched commands'
complete -c how -s v -l verbose -d 'Show detailed match diagnostics'
complete -c how -l lexical -d 'Rank with BM25 only'
complete -c how -l no-description -d 'Do not print descriptions to stderr'
complete -c how -s n -l results -r -d 'Number of results'
complete -c how -l platform -r -a 'auto common linux osx windows android freebsd netbsd openbsd sunos'
complete -c how -l shell -r -a 'auto common posix bash zsh fish nushell elvish xonsh murex powershell cmd'
complete -c how -l display-server -r -a 'auto common x11 wayland windows macos'
`

const powershellCompletion = `Register-ArgumentCompleter -Native -CommandName how -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $values = @(
        'help', 'init', 'model', 'index', 'random', 'gallery', 'explain', 'doctor', 'version', 'completions',
        '--help', '--version', '-n', '--results', '--json', '--table', '--explain', '--explain',
        '-v', '--verbose', '--lexical', '--no-description', '--platform', '--shell', '--display-server', '--all', '--query', '--no-color', '--brief'
    )
    $values | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`

const cmdCompletion = `-- how completion for cmd.exe through Clink.
-- Save as %LocalAppData%\clink\completions\how.lua.
-- Requires Clink 1.3.23 or newer for completion directories.
local how = clink.argmatcher("how")
how:addarg({
    "help", "init", "model", "index", "random", "gallery", "explain",
    "doctor", "version", "completions",
})
how:addflags({
    "-n", "--results", "--json", "--table", "--explain", "--explain",
    "--brief", "-v", "--verbose", "--lexical", "--no-description",
    "--platform", "--shell", "--display-server",
    "--all", "--query", "--no-color", "--help", "--version",
})
`
