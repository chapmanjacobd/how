package shell

import "testing"

func TestDetectFamily(t *testing.T) {
	tests := []struct {
		shell string
		want  string
	}{
		{"/usr/bin/fish", "fish"},
		{"/bin/bash", "bash"},
		{"/bin/zsh", "zsh"},
		{"/bin/sh", "posix"},
		{"/usr/bin/dash", "posix"},
		{"/usr/bin/tcsh", "posix"},
		{"", "posix"},
	}
	for _, tt := range tests {
		t.Setenv("SHELL", tt.shell)
		if got := DetectFamily(); got != tt.want {
			t.Errorf("DetectFamily() with SHELL=%q = %q, want %q", tt.shell, got, tt.want)
		}
	}
}
