// Package display detects the active graphical display server so recipes that
// only work on X11 or only on Wayland can be filtered.
package display

import (
	"fmt"
	"os"
	"strings"
)

const (
	// Common means the command works on either display server.
	Common = "common"
	X11    = "x11"
	// Wayland is the Wayland display server.
	Wayland = "wayland"
)

// Detect returns x11, wayland, or common for the current graphical session.
// XDG_SESSION_TYPE wins, with the display sockets as a fallback.
func Detect() string {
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

// Validate checks a display server value accepted from a flag.
func Validate(value string) error {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto", Common, X11, Wayland:
		return nil
	default:
		return fmt.Errorf("unsupported display server %q", value)
	}
}
