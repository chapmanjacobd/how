// Package display detects the active graphical environment so recipes that
// only work on X11, Wayland, Windows, or macOS can be filtered.
package display

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

const (
	// Common means the command works on every display environment.
	Common = "common"
	X11    = "x11"
	// Wayland is the Wayland display server.
	Wayland = "wayland"
	// Windows is the native Windows desktop.
	Windows = "windows"
	// MacOS is the native macOS desktop.
	MacOS = "macos"
)

// Detect returns the native desktop environment for the current platform, or
// x11, wayland, or common for Linux and other Unix-like systems.
// XDG_SESSION_TYPE wins, with the display sockets as a fallback.
func Detect() string {
	return detectFor(runtime.GOOS)
}

func detectFor(goos string) string {
	switch goos {
	case "windows":
		return Windows
	case "darwin":
		return MacOS
	}
	switch sessionType := strings.ToLower(strings.TrimSpace(os.Getenv("XDG_SESSION_TYPE"))); sessionType {
	case X11:
		return X11
	case Wayland:
		return Wayland
	case "tty":
		return Common
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return Wayland
	}
	if os.Getenv("DISPLAY") != "" {
		return X11
	}
	return Common
}

// Validate checks a display environment value accepted from a flag.
func Validate(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto", Common, X11, Wayland, Windows, MacOS:
		return nil
	default:
		return fmt.Errorf("unsupported display environment %q", value)
	}
}
