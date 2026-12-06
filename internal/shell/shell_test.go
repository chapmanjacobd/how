package shell

import (
	"strings"
	"testing"
)

func TestScriptContainsBinding(t *testing.T) {
	tests := []struct {
		shell string
		want  string
	}{
		{"zsh", "bindkey '^G' _how_widget"},
		{"bash", `bind -x '"\C-g": _how_widget'`},
		{"fish", `bind \cg _how_widget`},
	}
	for _, tt := range tests {
		script, err := Script(tt.shell)
		if err != nil {
			t.Fatalf("Script(%q) error = %v", tt.shell, err)
		}
		if !strings.Contains(script, tt.want) {
			t.Errorf("Script(%q) does not contain %q", tt.shell, tt.want)
		}
	}
}

func TestScriptRejectsUnknownShell(t *testing.T) {
	if _, err := Script("tcsh"); err == nil {
		t.Fatal("Script(tcsh) error = nil, want error")
	}
}
