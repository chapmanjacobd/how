//go:build !windows

package shell

// parentShellName has no portable implementation outside Windows, where shell
// detection uses $SHELL.
func parentShellName() string {
	return ""
}
