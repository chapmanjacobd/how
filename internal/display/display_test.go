package display

import "testing"

func TestDetect(t *testing.T) {
	tests := []struct {
		name           string
		sessionType    string
		waylandDisplay string
		display        string
		want           string
	}{
		{name: "x11 session type", sessionType: "x11", want: X11},
		{name: "wayland session type", sessionType: "wayland", want: Wayland},
		{name: "tty session type", sessionType: "tty", display: ":0", want: Common},
		{name: "wayland socket", waylandDisplay: "wayland-0", want: Wayland},
		{name: "x11 socket", display: ":0", want: X11},
		{name: "no graphical session", want: Common},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_SESSION_TYPE", tt.sessionType)
			t.Setenv("WAYLAND_DISPLAY", tt.waylandDisplay)
			t.Setenv("DISPLAY", tt.display)
			if got := Detect(); got != tt.want {
				t.Errorf("Detect() = %q, want %q", got, tt.want)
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
		{"X11", true},
		{"xorg", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if err := Validate(tt.value); (err == nil) != tt.ok {
				t.Errorf("Validate(%q) error = %v, want ok = %v", tt.value, err, tt.ok)
			}
		})
	}
}
