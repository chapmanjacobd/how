package shell

import "testing"

func TestDetectFamily(t *testing.T) {
	tests := []struct {
		name         string
		goos         string
		shellPath    string
		parent       string
		psModulePath string
		comSpec      string
		want         string
	}{
		{name: "fish", goos: "linux", shellPath: "/usr/bin/fish", want: "fish"},
		{name: "nushell", goos: "linux", shellPath: "/usr/bin/nu", want: "nushell"},
		{name: "nushell alias", goos: "linux", shellPath: "/usr/bin/nushell", want: "nushell"},
		{name: "elvish", goos: "linux", shellPath: "/usr/bin/elvish", want: "elvish"},
		{name: "xonsh", goos: "linux", shellPath: "/usr/bin/xonsh", want: "xonsh"},
		{name: "murex", goos: "linux", shellPath: "/usr/bin/murex", want: "murex"},
		{name: "xonsh on windows", goos: "windows", shellPath: `C:\Python\Scripts\xonsh.exe`, want: "xonsh"},
		{name: "bash", goos: "linux", shellPath: "/bin/bash", want: "bash"},
		{name: "zsh", goos: "linux", shellPath: "/bin/zsh", want: "zsh"},
		{name: "sh", goos: "linux", shellPath: "/bin/sh", want: "posix"},
		{name: "dash", goos: "linux", shellPath: "/usr/bin/dash", want: "posix"},
		{name: "tcsh", goos: "linux", shellPath: "/usr/bin/tcsh", want: "posix"},
		{name: "unset on unix", goos: "linux", want: "posix"},
		{name: "windows powershell", goos: "windows", psModulePath: `C:\Program Files\PowerShell\Modules`, want: "powershell"},
		{name: "windows powershell core path", goos: "windows", shellPath: `C:\Program Files\PowerShell\7\pwsh.exe`, want: "powershell"},
		{name: "windows ps1 alias", goos: "windows", shellPath: "ps1", want: "powershell"},
		{name: "windows powershell parent", goos: "windows", parent: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, comSpec: `C:\Windows\System32\cmd.exe`, want: "powershell"},
		{name: "windows cmd parent wins over PSModulePath", goos: "windows", parent: `C:\Windows\System32\cmd.exe`, psModulePath: "system-wide", want: "cmd"},
		{name: "windows cmd without parent", goos: "windows", comSpec: `C:\Windows\System32\cmd.exe`, want: "cmd"},
		{name: "windows git bash parent", goos: "windows", parent: `C:\Program Files\Git\bin\bash.exe`, psModulePath: "system-wide", want: "bash"},
		{name: "windows explicit shell wins", goos: "windows", shellPath: `C:\Program Files\Git\bin\bash.exe`, parent: `C:\Windows\System32\cmd.exe`, want: "bash"},
		{name: "windows default", goos: "windows", want: "powershell"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detect(tt.goos, tt.shellPath, tt.parent, tt.psModulePath, tt.comSpec); got != tt.want {
				t.Errorf("detect() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetectUsesProcessEnvironment(t *testing.T) {
	t.Setenv("SHELL", "/opt/fish/bin/fish")
	if got := Detect(); got != "fish" {
		t.Errorf("Detect() = %q, want fish", got)
	}
	if got := DetectFamily(); got != "fish" {
		t.Errorf("DetectFamily() = %q, want fish", got)
	}

	t.Setenv("SHELL", "/bin/sh")
	if got := DetectFamily(); got != "posix" {
		t.Errorf("DetectFamily() = %q, want posix", got)
	}
	if got := Detect(); got == "posix" || got == "" {
		t.Errorf("Detect() = %q, want an integration shell", got)
	}
}
