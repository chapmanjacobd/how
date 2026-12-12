// Package command identifies commands available in the current environment.
package command

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

// Set contains executable names discovered on PATH.
type Set struct {
	names           map[string]struct{}
	caseInsensitive bool
	enabled         bool
}

// Scan returns the commands available through the current process PATH.
func Scan() Set {
	return ScanPath(os.Getenv("PATH"))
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
	name := Name(commandLine)
	if name == "" {
		return false
	}
	builtinName := name
	if runtime.GOOS == "windows" {
		builtinName = strings.ToLower(builtinName)
	}
	if shellBuiltins[builtinName] {
		return true
	}
	if strings.ContainsAny(name, `/\`) {
		info, err := os.Stat(name)
		if err != nil || info.IsDir() {
			return false
		}
		if runtime.GOOS == "windows" {
			return windowsExecutable(filepath.Base(name))
		}
		return info.Mode()&0o111 != 0
	}
	if s.caseInsensitive {
		name = strings.ToLower(name)
	}
	_, ok := s.names[name]
	return ok
}

// FilterAvailable keeps entries whose leading command is available.
func FilterAvailable(entries []index.Entry, installed Set) []index.Entry {
	filtered := make([]index.Entry, 0, len(entries))
	for _, entry := range entries {
		if installed.Available(entry.Command) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// Name returns the leading command name, skipping a simple environment
// assignment such as GIT_OPTIONAL_LOCKS=0.
func Name(commandLine string) string {
	for _, word := range strings.Fields(commandLine) {
		if isEnvAssignment(word) {
			continue
		}
		return strings.Trim(word, `"'([{`)
	}
	return ""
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
	pathtype := strings.ToLower(os.Getenv("PATHEXT"))
	if pathtype == "" {
		pathtype = ".com;.exe;.bat;.cmd"
	}
	for _, allowed := range strings.Split(pathtype, ";") {
		if strings.TrimSpace(allowed) == ext {
			return true
		}
	}
	return false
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
