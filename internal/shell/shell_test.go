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
		{"powershell", "Set-PSReadLineKeyHandler -Chord 'Ctrl+g'"},
		{"pwsh", "Set-PSReadLineKeyHandler -Chord 'Ctrl+g'"},
		{"ps1", "Set-PSReadLineKeyHandler -Chord 'Ctrl+g'"},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			script, err := Script(tt.shell)
			if err != nil {
				t.Fatalf("Script(%q) error = %v", tt.shell, err)
			}
			if !strings.Contains(script, tt.want) {
				t.Errorf("Script(%q) does not contain %q", tt.shell, tt.want)
			}
		})
	}
}

func TestWidgetScriptsSuppressDescriptions(t *testing.T) {
	for _, name := range []string{"zsh", "bash", "fish", "powershell"} {
		for _, pick := range []bool{false, true} {
			script, err := ScriptWithOptions(name, Options{Pick: pick})
			if err != nil {
				t.Fatalf("ScriptWithOptions(%q, pick=%v) error = %v", name, pick, err)
			}
			if !strings.Contains(script, "--no-description") {
				t.Errorf("%s widget (pick=%v) does not suppress descriptions:\n%s", name, pick, script)
			}
		}
	}
}

func TestPickScriptUsesFzfAndFallsBack(t *testing.T) {
	for _, name := range []string{"zsh", "bash", "fish", "powershell"} {
		t.Run(name, func(t *testing.T) {
			script, err := ScriptWithOptions(name, Options{Pick: true})
			if err != nil {
				t.Fatalf("ScriptWithOptions(%q) error = %v", name, err)
			}
			if !strings.Contains(script, "how -n 5") || !strings.Contains(script, "fzf") {
				t.Errorf("%s picker does not use fzf with several results:\n%s", name, script)
			}
			if !strings.Contains(script, "how --") {
				t.Errorf("%s picker has no non-fzf fallback:\n%s", name, script)
			}
		})
	}
}

func TestCompletionContainsSubcommands(t *testing.T) {
	for _, name := range []string{"zsh", "bash", "fish", "powershell"} {
		t.Run(name, func(t *testing.T) {
			script, err := Completion(name)
			if err != nil {
				t.Fatalf("Completion(%q) error = %v", name, err)
			}
			for _, want := range []string{"init", "index", "random", "gallery", "doctor", "platform", "table", "no-description", "verbose", "all"} {
				if !strings.Contains(script, want) {
					t.Errorf("%s completion does not contain %q:\n%s", name, want, script)
				}
			}
		})
	}
}

func TestCompletionRejectsCmd(t *testing.T) {
	if _, err := Completion("cmd"); err == nil {
		t.Fatal("Completion(cmd) error = nil, want error")
	}
}

func TestScriptRejectsUnknownShell(t *testing.T) {
	if _, err := Script("tcsh"); err == nil {
		t.Fatal("Script(tcsh) error = nil, want error")
	}
}

func TestScriptRejectsCmdWithoutWidget(t *testing.T) {
	if _, err := Script("cmd"); err == nil {
		t.Fatal("Script(cmd) error = nil, want error")
	}
}
