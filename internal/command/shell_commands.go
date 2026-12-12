package command

import "strings"

// addCommandOutput adds one command name per output line. Shell discovery uses
// a line-oriented format so names can be added without starting a process for
// each reference entry.
func addCommandOutput(set *Set, output string) {
	for _, line := range strings.Split(output, "\n") {
		name := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if name != "" {
			set.add(name)
		}
	}
}
