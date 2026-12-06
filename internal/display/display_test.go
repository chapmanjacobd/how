package display

import "testing"

func TestDetect(t *testing.T) {
	tests := []struct {
		name           string
		goos           string
		sessionType    string
		waylandDisplay string
		display        string
		want           string
	}{
		{name: "windows desktop", goos: "windows", sessionType: "x11", want: Windows},
		{name: "macos desktop", goos: "darwin", display: ":0", want: MacOS},
		{name: "x11 session type", goos: "linux", sessionType: "x11", want: X11},
		{name: "wayland session type", goos: "linux", sessionType: "wayland", want: Wayland},
		{name: "tty session type", goos: "linux", sessionType: "tty", display: ":0", want: Common},
		{name: "wayland socket", goos: "linux", waylandDisplay: "wayland-0", want: Wayland},
		{name: "x11 socket", goos: "linux", display: ":0", want: X11},
		{name: "no graphical session", goos: "linux", want: Common},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_SESSION_TYPE", tt.sessionType)
			t.Setenv("WAYLAND_DISPLAY", tt.waylandDisplay)
			t.Setenv("DISPLAY", tt.display)
			if got := detectFor(tt.goos); got != tt.want {
				t.Errorf("detectFor(%q) = %q, want %q", tt.goos, got, tt.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		value string
		ok    bool
	}{
		{"", true},
		{"auto", true},
		{"common", true},
		{"x11", true},
		{"wayland", true},
		{"windows", true},
		{"macos", true},
		{"X11", true},
		{"Windows", true},
		{"macOS", true},
		{"xorg", false},
		{"osx", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if err := Validate(tt.value); (err == nil) != tt.ok {
				t.Errorf("Validate(%q) error = %v, want ok = %v", tt.value, err, tt.ok)
			}
		})
	}
}
