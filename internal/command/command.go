// Package command identifies commands available in the current environment.
package command

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
	"mvdan.cc/sh/v3/syntax"
)

// Set contains command names available in the current environment.
type Set struct {
	names           map[string]struct{}
	caseInsensitive bool
	enabled         bool
}

// Scan returns the commands available through the current process environment.
func Scan() Set {
	set := ScanPath(os.Getenv("PATH"))
	scanShellCommands(&set)
	return set
}

// ScanPath reads each PATH directory once and records its executable names.
// Unreadable or stale PATH entries are ignored because they are not usable
// commands and are common in long-lived shell environments.
func ScanPath(path string) Set {
	set := Set{
		names:           make(map[string]struct{}),
		caseInsensitive: runtime.GOOS == "windows",
		enabled:         true,
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			dir = "."
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			info, err := os.Stat(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			if info.IsDir() {
				continue
			}
			if runtime.GOOS == "windows" {
				if !windowsExecutable(entry.Name()) {
					continue
				}
			} else if info.Mode()&0o111 == 0 {
				continue
			}
			set.add(entry.Name())
		}
	}
	return set
}

// Available reports whether command can be run in this environment.
func (s Set) Available(commandLine string) bool {
	if !s.enabled {
		return false
	}
	wrappers, name := commandParts(commandLine)
	if name == "" {
		return false
	}
	for _, wrapper := range wrappers {
		if !s.availableName(wrapper) {
			return false
		}
	}
	return s.availableName(name)
}

func (s Set) availableName(name string) bool {
	builtinName := name
	if runtime.GOOS == "windows" {
		builtinName = strings.ToLower(builtinName)
	}
	if shellBuiltins[builtinName] {
		return true
	}
	if strings.ContainsAny(name, `/\`) {
		if runtime.GOOS == "windows" {
			return windowsPathAvailable(name)
		}
		info, err := os.Stat(name)
		if err != nil || info.IsDir() {
			return false
		}
		return info.Mode()&0o111 != 0
	}
	if s.caseInsensitive {
		name = strings.ToLower(name)
	}
	_, ok := s.names[name]
	return ok
}

// FilterAvailable keeps entries whose executable and launch wrappers are
// available. Cheat sheets also inspect nested shell commands and may fall
// back to their page identity for syntax-only examples.
func FilterAvailable(entries []index.Entry, installed Set) []index.Entry {
	filtered := make([]index.Entry, 0, len(entries))
	for _, entry := range entries {
		if index.CheatPageName(entry) == "" {
			if installed.Available(entry.Command) {
				filtered = append(filtered, entry)
			}
			continue
		}
		if availableShellLine(entry.Command, installed) || availableCheatIdentity(entry, installed) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func availableShellLine(commandLine string, installed Set) bool {
	names, parsed := shellCommandNames(commandLine)
	if !parsed {
		return installed.Available(commandLine)
	}
	if len(names) == 0 {
		return false
	}
	for _, name := range names {
		if !installed.Available(name) {
			return false
		}
	}
	return true
}

func availableCheatIdentity(entry index.Entry, installed Set) bool {
	name := index.CheatPageName(entry)
	if name == "" {
		return false
	}
	if installed.Available(name) {
		return true
	}

	lowerName := strings.ToLower(name)
	for _, keyword := range entry.Keywords {
		keyword = strings.TrimSpace(keyword)
		if keyword == "" || !strings.HasPrefix(lowerName, strings.ToLower(keyword)+"-") {
			continue
		}
		if installed.Available(keyword) {
			return true
		}
	}
	return false
}

func shellCommandNames(commandLine string) ([]string, bool) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(commandLine), "")
	if err != nil {
		return nil, false
	}

	var names []string
	seen := make(map[string]bool)
	syntax.Walk(file, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}

		words := make([]string, 0, len(call.Args))
		for _, arg := range call.Args {
			words = append(words, arg.Lit())
		}
		wrappers, name := commandParts(strings.Join(words, " "))
		for _, candidate := range append(wrappers, name) {
			if isCommandPlaceholder(candidate) || seen[candidate] {
				continue
			}
			seen[candidate] = true
			names = append(names, candidate)
		}
		return true
	})
	return names, true
}

func isCommandPlaceholder(name string) bool {
	name = strings.TrimSpace(name)
	return strings.HasPrefix(name, "{{") && strings.HasSuffix(name, "}}")
}

// Name returns the executable name, skipping environment assignments and
// transparent command-launch wrappers such as sudo.
func Name(commandLine string) string {
	_, name := commandParts(commandLine)
	return name
}

func commandParts(commandLine string) (wrappers []string, name string) {
	words := strings.Fields(commandLine)
	for len(words) > 0 {
		word := strings.Trim(words[0], `"'([{`)
		if isEnvAssignment(word) {
			words = words[1:]
			continue
		}
		if !isTransparentWrapper(word) || len(words) == 1 {
			return wrappers, word
		}
		wrappers = append(wrappers, word)
		words = skipWrapperOptions(word, words[1:])
	}
	if len(wrappers) > 0 {
		return wrappers[:len(wrappers)-1], wrappers[len(wrappers)-1]
	}
	return wrappers, ""
}

func isTransparentWrapper(word string) bool {
	switch word {
	case "chrt", "doas", "env", "ionice", "nice", "nohup",
		"runuser", "setsid", "stdbuf", "sudo", "taskset", "timeout":
		return true
	default:
		return false
	}
}

func skipWrapperOptions(wrapper string, words []string) []string {
	for len(words) > 0 {
		word := words[0]
		if word == "--" {
			return words[1:]
		}
		if !strings.HasPrefix(word, "-") {
			if wrapper == "timeout" {
				return skipTimeoutDuration(words)
			}
			if wrapper == "chrt" {
				return skipChrtPriority(words)
			}
			if isEnvAssignment(word) {
				words = words[1:]
				continue
			}
			return words
		}
		words = words[1:]
		if wrapperOptionTakesValue(wrapper, word) && len(words) > 0 && !strings.Contains(word, "=") {
			words = words[1:]
		}
	}
	return words
}

func skipTimeoutDuration(words []string) []string {
	if len(words) == 0 {
		return words
	}
	return words[1:]
}

func skipChrtPriority(words []string) []string {
	if len(words) == 0 {
		return words
	}
	return words[1:]
}

func wrapperOptionTakesValue(wrapper, option string) bool {
	switch wrapper {
	case "sudo", "doas":
		return sudoOptionTakesValue(option)
	case "chrt":
		switch option {
		case "-T", "-P", "-D", "--sched-runtime", "--sched-period",
			"--sched-deadline":
			return true
		}
	case "env":
		switch option {
		case "-C", "-u", "--chdir", "--unset":
			return true
		}
	case "ionice":
		switch option {
		case "-c", "-n", "-p":
			return true
		}
	case "nice":
		return option == "-n" || option == "--adjustment"
	case "runuser":
		switch option {
		case "-g", "-G", "-u", "--group", "--supp-group", "--user":
			return true
		}
	case "taskset":
		switch option {
		case "-c", "-p", "--cpu-list", "--cpu-mask", "--pid":
			return true
		}
	case "stdbuf":
		switch option {
		case "-i", "-o", "-e", "--input", "--output", "--error":
			return true
		}
	case "timeout":
		return option == "-k" || option == "--kill-after"
	}
	return false
}

func sudoOptionTakesValue(option string) bool {
	switch option {
	case "-C", "-D", "-g", "-p", "-R", "-r", "-T", "-U", "-u",
		"--chdir", "--close-from", "--group", "--host", "--prompt",
		"--role", "--type", "--user":
		return true
	default:
		return false
	}
}

func (s *Set) add(name string) {
	if s.caseInsensitive {
		name = strings.ToLower(name)
	}
	s.names[name] = struct{}{}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(name))
		if ext != "" {
			s.names[strings.TrimSuffix(name, ext)] = struct{}{}
		}
	}
}

func windowsExecutable(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return false
	}
	for _, allowed := range windowsExtensions() {
		if allowed == ext {
			return true
		}
	}
	return false
}

func windowsPathAvailable(name string) bool {
	for _, candidate := range windowsPathCandidates(name) {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() && windowsExecutable(filepath.Base(candidate)) {
			return true
		}
	}
	return false
}

func windowsPathCandidates(name string) []string {
	candidates := []string{name}
	if filepath.Ext(name) != "" {
		return candidates
	}
	for _, ext := range windowsExtensions() {
		candidates = append(candidates, name+ext)
	}
	return candidates
}

func windowsExtensions() []string {
	pathtype := strings.ToLower(os.Getenv("PATHEXT"))
	if pathtype == "" {
		pathtype = ".com;.exe;.bat;.cmd"
	}
	var extensions []string
	for _, ext := range strings.FieldsFunc(pathtype, func(r rune) bool {
		return r == ';' || r == ':'
	}) {
		ext = strings.TrimSpace(ext)
		if len(ext) > 1 && ext[0] == '.' {
			extensions = append(extensions, ext)
		}
	}
	if len(extensions) == 0 {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	return extensions
}

func isEnvAssignment(word string) bool {
	name, value, ok := strings.Cut(word, "=")
	if !ok || name == "" || value == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '_' || c >= 'A' && c <= 'Z' {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

var shellBuiltins = map[string]bool{
	"[": true, "]": true, "alias": true, "bg": true, "break": true,
	"builtin": true, "case": true, "cd": true, "command": true,
	"continue": true, "dirs": true, "echo": true, "eval": true,
	"exec": true, "exit": true, "export": true, "false": true,
	"fc": true, "fg": true, "function": true, "getopts": true,
	"hash": true, "help": true, "history": true, "jobs": true,
	"let": true, "local": true, "logout": true, "popd": true,
	"printf": true, "pushd": true, "pwd": true, "read": true,
	"readonly": true, "return": true, "set": true, "shift": true,
	"source": true, "test": true, "times": true, "trap": true,
	"type": true, "typeset": true, "ulimit": true, "umask": true,
	"unalias": true, "unset": true, "wait": true, "while": true,
	"until": true, "for": true, "if": true, "select": true,
	"true": true,
}
