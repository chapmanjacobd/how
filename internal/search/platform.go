package search

import "strings"

func normalizeShell(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto", "sh", "dash", "ash", "ksh", "mksh", "posix":
		return "posix"
	case "common":
		return "common"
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
	case "cmd.exe":
		return "cmd"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

func posixShell(name string) bool {
	switch name {
	case "posix", "bash", "zsh":
		return true
	default:
		return false
	}
}

// shellSpecific reports whether an entry is written for the active shell.
func (s *Searcher) shellSpecific(entryShell string) bool {
	if strings.TrimSpace(s.shell) == "" {
		return false
	}
	current := normalizeShell(s.shell)
	if current == "common" {
		return false
	}
	for _, want := range strings.Split(entryShell, ",") {
		if strings.ToLower(strings.TrimSpace(want)) == current {
			return true
		}
	}
	return false
}

// platformOK reports whether an entry applies to the active tldr platform.
// Entries without a platform restriction are always eligible. "unix" is a
// recipe-only alias for every Unix-like platform.
func (s *Searcher) platformOK(entryPlatform string) bool {
	entryPlatform = strings.TrimSpace(entryPlatform)
	if entryPlatform == "" {
		return true
	}
	current := strings.ToLower(strings.TrimSpace(s.platform))
	for _, want := range strings.Split(entryPlatform, ",") {
		switch strings.ToLower(strings.TrimSpace(want)) {
		case "", "common", "all":
			return true
		case "unix":
			if unixPlatform(current) {
				return true
			}
		default:
			if want == current && current != "" && current != "common" {
				return true
			}
		}
	}
	return false
}

func unixPlatform(name string) bool {
	switch name {
	case "linux", "osx", "android", "freebsd", "netbsd", "openbsd", "sunos":
		return true
	default:
		return false
	}
}

// shellOK reports whether an entry is compatible with the active shell.
// Entries without a shell restriction are always eligible. "posix" entries are
// eligible in POSIX-like shells, but not in fish, PowerShell, or cmd.
func (s *Searcher) shellOK(entryShell string) bool {
	entryShell = strings.TrimSpace(entryShell)
	if entryShell == "" || strings.EqualFold(entryShell, "common") {
		return true
	}
	current := normalizeShell(s.shell)
	if current == "common" {
		return false
	}
	for _, want := range strings.Split(entryShell, ",") {
		want = strings.ToLower(strings.TrimSpace(want))
		switch want {
		case "", "common", "all":
			return true
		case "posix", "sh":
			if posixShell(current) {
				return true
			}
		default:
			if want == current {
				return true
			}
		}
	}
	return false
}

// displayServerOK reports whether an entry is compatible with the active
// display environment. Entries without a display environment restriction are
// always eligible. X11, Wayland, Windows, and macOS entries are eligible only
// in the matching environment.
func (s *Searcher) displayServerOK(entryDisplayServer string) bool {
	entryDisplayServer = strings.TrimSpace(entryDisplayServer)
	if entryDisplayServer == "" || strings.EqualFold(entryDisplayServer, "common") {
		return true
	}
	current := normalizeDisplayServer(s.displayServer)
	for _, want := range strings.Split(entryDisplayServer, ",") {
		switch normalizeDisplayServer(want) {
		case "", "all", "common":
			return true
		case current:
			return true
		}
	}
	return false
}

func normalizeDisplayServer(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "x11", "xorg", "x":
		return "x11"
	case "wayland", "wl":
		return "wayland"
	case "windows", "win", "win32", "win64":
		return "windows"
	case "macos", "mac", "osx", "darwin":
		return "macos"
	case "", "auto", "all", "common":
		return "common"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}
