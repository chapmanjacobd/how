package docs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// windowsHelpKind identifies the non-interactive Windows help source used by
// lookupWindowsWith.
type windowsHelpKind uint8

const (
	windowsPowerShellHelp windowsHelpKind = iota
	windowsCmdHelp
	windowsApplicationHelp
)

type windowsHelpSource func(context.Context, string, windowsHelpKind) (string, error)

var powerShellParameterRE = regexp.MustCompile(`-[A-Za-z][A-Za-z0-9-]*`)
var powerShellParameterHeadingRE = regexp.MustCompile(`^(-[A-Za-z][A-Za-z0-9-]*)(?:\s+<([^>]+)>)?\s*$`)
var cmdOptionRE = regexp.MustCompile(`(?:^|[\s\[\(\|,])((?:/[-A-Za-z0-9?][A-Za-z0-9?_-]*|--[A-Za-z0-9][A-Za-z0-9-]*|-[A-Za-z0-9])(?:[:=][A-Za-z0-9_.-]+)?)`)
var cmdBracketValueRE = regexp.MustCompile(`^\[\s*(?:\[\s*[:=]?\s*\]\s*)?([A-Za-z][A-Za-z0-9_-]*)\s*\]`)

var powerShellHelpHeadings = map[string]bool{
	"NAME": true, "SYNOPSIS": true, "SYNTAX": true, "DESCRIPTION": true,
	"PARAMETERS": true, "INPUTS": true, "OUTPUTS": true, "NOTES": true,
	"RELATED LINKS": true, "EXAMPLES": true, "ALIASES": true, "REMARKS": true,
}

// ParsePowerShell parses the text emitted by Get-Help -Full for a cmdlet or
// provider command.
func ParsePowerShell(text string) []Option {
	lines := strings.Split(stripANSI(text), "\n")
	var options []Option
	for _, line := range powerShellSection(lines, "SYNTAX") {
		for _, option := range parsePowerShellSyntaxLine(line) {
			options = appendPowerShellOption(options, option)
		}
	}

	for _, parsed := range parsePowerShellParameters(powerShellSection(lines, "PARAMETERS")) {
		for i := range options {
			if strings.EqualFold(options[i].Long, parsed.Long) {
				mergeOption(&options[i], parsed)
				parsed = Option{}
				break
			}
		}
		if parsed.Long != "" {
			options = append(options, parsed)
		}
	}
	return options
}

func powerShellSection(lines []string, heading string) []string {
	start := -1
	for i, line := range lines {
		if strings.EqualFold(strings.TrimSpace(line), heading) {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if powerShellHelpHeadings[strings.ToUpper(strings.TrimSpace(lines[i]))] {
			end = i
			break
		}
	}
	return lines[start:end]
}

func parsePowerShellSyntaxLine(line string) []Option {
	var options []Option
	matches := powerShellParameterRE.FindAllStringIndex(line, -1)
	for _, match := range matches {
		if match[0] > 0 && isWordRune(rune(line[match[0]-1])) {
			// Do not treat the "-Noun" part of a cmdlet name such as
			// Get-ChildItem as a parameter.
			continue
		}
		name := line[match[0]:match[1]]
		if strings.EqualFold(name, "-CommonParameters") {
			continue
		}
		option := Option{Long: name}
		rest := strings.TrimLeft(line[match[1]:], " \t")
		rest = strings.TrimPrefix(rest, "]")
		rest = strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(rest, "<") {
			if end := strings.IndexByte(rest, '>'); end > 1 {
				option.TakesValue = true
				option.ValueName = powerShellValueName(rest[1:end])
			}
		} else if strings.HasPrefix(rest, "[<") {
			if end := strings.Index(rest, ">]"); end > 2 {
				option.TakesValue = true
				option.ValueName = powerShellValueName(rest[2:end])
			}
		} else if strings.HasPrefix(rest, "{") {
			if end := strings.IndexByte(rest, '}'); end > 1 {
				option.TakesValue = true
				option.ValueName = "value"
				option.Values = parsePowerShellChoices(rest[1:end])
			}
		}
		options = appendPowerShellOption(options, option)
	}
	return options
}

func powerShellValueName(value string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(value), ">"), "<"))
}

func parsePowerShellChoices(text string) []string {
	var values []string
	for _, value := range strings.Split(text, "|") {
		value = strings.TrimSpace(value)
		if isChoiceToken(value) {
			values = appendUniqueValues(values, value)
		}
	}
	return values
}

func parsePowerShellParameters(lines []string) []Option {
	var options []Option
	var current *Option
	var description []string
	flush := func() {
		if current == nil {
			return
		}
		current.Description = strings.Join(strings.Fields(strings.Join(description, " ")), " ")
		options = appendPowerShellOption(options, *current)
		current = nil
		description = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if match := powerShellParameterHeadingRE.FindStringSubmatch(trimmed); len(match) == 3 {
			flush()
			current = &Option{Long: match[1]}
			if match[2] != "" {
				current.TakesValue = true
				current.ValueName = strings.TrimSpace(match[2])
			}
			continue
		}
		if current == nil || trimmed == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "aliases:") {
			continue
		}
		description = append(description, trimmed)
	}
	flush()
	return options
}

func appendPowerShellOption(options []Option, option Option) []Option {
	for i := range options {
		if strings.EqualFold(options[i].Long, option.Long) {
			mergeOption(&options[i], option)
			return options
		}
	}
	return append(options, option)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// ParseCmd parses the syntax and option descriptions printed by cmd.exe and
// by native Windows applications using conventional slash or dash switches.
func ParseCmd(text string) []Option {
	var options []Option
	for _, line := range strings.Split(stripANSI(text), "\n") {
		matches := cmdOptionRE.FindAllStringIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		description := ""
		if len(matches) == 1 {
			description = strings.TrimSpace(line[matches[0][1]:])
			description = strings.TrimLeft(description, ":.- \t")
		}
		for _, match := range matches {
			start, end := match[0], match[1]
			if line[start] != '/' && line[start] != '-' {
				start++
			}
			option := parseCmdOption(line[start:end])
			if option.Long == "" {
				continue
			}
			if !option.TakesValue && strings.HasPrefix(option.Long, "/") {
				if value := cmdBracketValueRE.FindStringSubmatch(line[end:]); len(value) == 2 {
					option.OptionalValue = true
					option.Attached = true
					option.ValueName = value[1]
				}
			}
			if !option.TakesValue {
				rest := strings.TrimLeft(line[end:], " \t")
				if strings.HasPrefix(rest, "<") {
					if valueEnd := strings.IndexByte(rest, '>'); valueEnd > 1 {
						option.TakesValue = true
						option.ValueName = strings.TrimSpace(rest[1:valueEnd])
					}
				}
			}
			option.Description = description
			options = appendOrMerge(options, option)
		}
	}
	return dedupeOptions(options)
}

func parseCmdOption(token string) Option {
	option := Option{Long: token}
	if index := strings.IndexAny(token, ":="); index > 0 {
		option.Long = token[:index]
		option.TakesValue = true
		option.Attached = true
		value := cleanValueName(token[index+1:])
		if isCommonCmdChoice(value) {
			option.Values = []string{value}
			option.ValueName = "value"
		} else {
			option.ValueName = value
		}
		return option
	}
	return option
}

func isCommonCmdChoice(value string) bool {
	switch strings.ToLower(value) {
	case "auto", "off", "on", "false", "true", "yes", "no":
		return true
	default:
		return false
	}
}

func stripANSI(text string) string {
	return ansiRE.ReplaceAllString(text, "")
}

func lookupWindowsWith(ctx context.Context, names []string, source windowsHelpSource) (*Docs, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, kind := range windowsHelpKinds(name) {
			text, err := source(ctx, name, kind)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return nil, err
				}
				continue
			}
			var options []Option
			switch kind {
			case windowsPowerShellHelp:
				options = ParsePowerShell(text)
			case windowsCmdHelp, windowsApplicationHelp:
				options = ParseCmd(text)
			}
			if len(options) > 0 {
				return &Docs{Name: name, Options: options}, nil
			}
		}
	}
	return nil, ErrNotFound
}

func windowsHelpKinds(name string) []windowsHelpKind {
	switch {
	case IsPowerShellCommandName(name):
		if IsCmdBuiltin(name) {
			return []windowsHelpKind{
				windowsPowerShellHelp,
				windowsCmdHelp,
				windowsApplicationHelp,
			}
		}
		return []windowsHelpKind{windowsPowerShellHelp}
	case IsCmdBuiltin(name):
		return []windowsHelpKind{windowsCmdHelp}
	default:
		return []windowsHelpKind{windowsApplicationHelp}
	}
}

func lookupWindows(ctx context.Context, names []string) (*Docs, error) {
	return lookupWindowsWith(ctx, names, renderWindowsHelp)
}

func renderWindowsHelp(ctx context.Context, name string, kind windowsHelpKind) (string, error) {
	if !safeWindowsHelpName(name) {
		return "", ErrNotFound
	}
	switch kind {
	case windowsPowerShellHelp:
		return renderPowerShellHelp(ctx, name)
	case windowsCmdHelp:
		return renderCmdHelp(ctx, name)
	case windowsApplicationHelp:
		return renderWindowsApplicationHelp(ctx, name)
	default:
		return "", ErrNotFound
	}
}

func renderPowerShellHelp(ctx context.Context, name string) (string, error) {
	path, err := firstExecutable("pwsh", "powershell.exe", "powershell")
	if err != nil {
		return "", err
	}
	script := "$ErrorActionPreference = 'Stop'; Get-Help -Name " +
		powerShellQuote(name) + " -Full -UICulture en-US | Out-String -Width 4096"
	cmd := exec.CommandContext(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "POWERSHELL_TELEMETRY_OPTOUT=1")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func renderCmdHelp(ctx context.Context, name string) (string, error) {
	path, err := firstExecutable("cmd.exe", "cmd")
	if err != nil {
		return "", err
	}
	// /d disables AutoRun registry commands. Passing the validated name as a
	// separate argument keeps it out of a user-controlled command string.
	cmd := exec.CommandContext(ctx, path, "/d", "/c", "help", name)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func renderWindowsApplicationHelp(ctx context.Context, name string) (string, error) {
	if IsPowerShellCommandName(name) ||
		(IsCmdBuiltin(name) && !strings.EqualFold(strings.TrimSuffix(name, ".exe"), "cmd")) {
		return "", ErrNotFound
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".exe" && ext != ".com" {
		// Do not execute batch files, scripts, or other user-controlled
		// command processors while collecting optional documentation.
		return "", ErrNotFound
	}
	cmd := exec.CommandContext(ctx, path, "/?")
	out, err := cmd.CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}
	if len(out) == 0 {
		return "", err
	}
	return string(out), nil
}

func firstExecutable(names ...string) (string, error) {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	wantPowerShell := false
	for _, name := range names {
		if strings.EqualFold(name, "powershell") || strings.EqualFold(name, "powershell.exe") {
			wantPowerShell = true
			break
		}
	}
	if wantPowerShell {
		if root := os.Getenv("SystemRoot"); root != "" {
			path := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
			if _, err := os.Stat(path); err == nil {
				return path, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

func powerShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func safeWindowsHelpName(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\;&|<>()"'`) {
		return false
	}
	for _, r := range name {
		if !isWordRune(r) && r != '-' && r != '.' && r != '+' {
			return false
		}
	}
	return true
}

// IsPowerShellCommandName reports whether name has the form of a known
// approved PowerShell cmdlet verb followed by a noun.
func IsPowerShellCommandName(name string) bool {
	if powerShellAliases[strings.ToLower(name)] {
		return true
	}
	parts := strings.SplitN(name, "-", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	for _, r := range parts[0] + parts[1] {
		if !isWordRune(r) {
			return false
		}
	}
	return powerShellVerbs[strings.ToLower(parts[0])]
}

var powerShellVerbs = map[string]bool{
	"add": true, "clear": true, "close": true, "compare": true, "complete": true,
	"connect": true, "convert": true, "copy": true, "debug": true, "disable": true,
	"disconnect": true, "dismount": true, "edit": true, "enable": true, "enter": true,
	"exit": true, "expand": true, "export": true, "find": true, "foreach": true,
	"format": true, "get": true, "grant": true, "group": true, "import": true,
	"invoke": true, "join": true, "limit": true, "lock": true, "measure": true,
	"move": true, "new": true, "open": true, "optimize": true, "out": true,
	"ping": true, "pop": true, "protect": true, "publish": true, "push": true,
	"read": true, "receive": true, "register": true, "remove": true, "rename": true,
	"repair": true, "request": true, "reset": true, "resize": true, "resolve": true,
	"restart": true, "restore": true, "resume": true, "revoke": true, "save": true,
	"search": true, "select": true, "send": true, "set": true, "show": true,
	"skip": true, "sort": true, "split": true, "start": true, "step": true,
	"stop": true, "submit": true, "suspend": true, "tee": true, "test": true,
	"trace": true, "unblock": true, "undo": true, "uninstall": true, "unlock": true,
	"unregister": true, "update": true, "use": true, "wait": true, "where": true,
	"write": true,
}

var powerShellAliases = map[string]bool{
	"cat": true, "cd": true, "chdir": true, "clc": true, "clear": true,
	"copy": true, "cp": true, "del": true, "dir": true, "echo": true,
	"erase": true, "fc": true, "gci": true, "gc": true, "gcm": true,
	"gdr": true, "gi": true, "gl": true, "gps": true, "group": true,
	"gsv": true, "h": true, "history": true, "ii": true, "kill": true,
	"ls": true, "measure": true, "md": true, "mkdir": true, "more": true,
	"mount": true, "move": true, "mv": true, "ni": true, "popd": true,
	"pushd": true, "pwd": true, "rd": true, "ren": true, "rename": true,
	"ri": true, "rm": true, "rmdir": true, "rni": true, "sal": true,
	"select": true, "sls": true, "sleep": true, "sort": true, "start": true,
	"tee": true, "type": true, "where": true, "write": true,
}

var cmdBuiltins = map[string]bool{
	"assoc": true, "break": true, "call": true, "cd": true, "chcp": true,
	"chdir": true, "cls": true, "cmd": true, "color": true, "copy": true,
	"date": true, "del": true, "dir": true, "dpath": true, "echo": true,
	"endlocal": true, "erase": true, "exit": true, "for": true, "ftype": true,
	"goto": true, "help": true, "if": true, "md": true, "mkdir": true,
	"mklink": true, "move": true, "path": true, "pause": true, "popd": true,
	"prompt": true, "pushd": true, "rd": true, "recover": true, "rem": true,
	"ren": true, "rename": true, "replace": true, "rmdir": true, "set": true,
	"setlocal": true, "shift": true, "start": true, "subst": true, "time": true,
	"title": true, "type": true, "ver": true, "verify": true, "vol": true,
}

// IsCmdBuiltin reports whether name is a cmd.exe built-in command.
func IsCmdBuiltin(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, ".exe"))
	return cmdBuiltins[name]
}
