// Package docs reads locally installed man pages and shell completion files.
// It is used only as a grounded vocabulary for command composition: every
// option it returns was found in local documentation.
package docs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrNotFound means no usable local documentation was found.
var ErrNotFound = errors.New("no local documentation found")

// Option is one documented command-line option.
type Option struct {
	Long        string
	Short       string
	Description string
	TakesValue  bool
	Source      string
}

// Docs is the option vocabulary for one command.
type Docs struct {
	Name    string
	Options []Option
	Sources []string
}

// Lookup finds documentation for base, optionally qualified by sub.
func Lookup(base, sub string) (*Docs, error) {
	base = strings.TrimSpace(base)
	if base == "" || strings.ContainsAny(base, `/\`) {
		return nil, ErrNotFound
	}

	names := []string{base}
	if sub != "" && looksLikeSubcommand(sub) {
		names = []string{base + "-" + sub, base}
	}

	for _, name := range names {
		doc, err := lookupMan(name)
		if err == nil && len(doc.Options) > 0 {
			return doc, nil
		}
	}

	if doc, err := lookupCompletions(base); err == nil && len(doc.Options) > 0 {
		return doc, nil
	}
	return nil, ErrNotFound
}

func looksLikeSubcommand(sub string) bool {
	if sub == "" || strings.HasPrefix(sub, "-") {
		return false
	}
	if strings.HasPrefix(sub, ".") || strings.HasPrefix(sub, "~") ||
		strings.ContainsAny(sub, `/\{}`) {
		return false
	}
	for _, r := range sub {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func lookupMan(name string) (*Docs, error) {
	path := manPath(name)
	if path == "" {
		return nil, ErrNotFound
	}
	text, err := renderMan(name)
	if err != nil {
		return nil, err
	}
	options := ParseMan(text)
	if len(options) == 0 {
		return nil, ErrNotFound
	}
	return &Docs{Name: name, Options: options, Sources: []string{path}}, nil
}

func manPath(name string) string {
	path, err := exec.LookPath("man")
	if err != nil {
		return ""
	}
	cmd := exec.Command(path, "-w", name)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return ""
	}
	line := strings.TrimSpace(lines[0])
	if line == "" || !filepath.IsAbs(line) {
		return ""
	}
	return line
}

func renderMan(name string) (string, error) {
	path, err := exec.LookPath("man")
	if err != nil {
		return "", err
	}
	cmd := exec.Command(path, "-P", "cat", name)
	cmd.Env = append(os.Environ(),
		"LC_ALL=C",
		"LANG=C",
		"MANWIDTH=120",
		"GROFF_NO_SGR=1",
		"MANPAGER=cat",
		"PAGER=cat",
		"TERM=dumb",
	)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return stripOverstrike(string(out)), nil
}

func stripOverstrike(text string) string {
	out := make([]rune, 0, len(text))
	for _, r := range text {
		if r == '\b' {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

var (
	optionLineRE = regexp.MustCompile(`^(\S.*?)\s{2,}(.*)$`)
	ansiRE       = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
)

// ParseMan parses a rendered man page and returns its option list.
func ParseMan(text string) []Option {
	text = ansiRE.ReplaceAllString(text, "")
	lines := strings.Split(text, "\n")
	var options []Option

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.HasPrefix(trimmed, "-") || !hasIndent(line) {
			continue
		}

		spec := trimmed
		description := ""
		if match := optionLineRE.FindStringSubmatch(trimmed); len(match) == 3 {
			spec = match[1]
			description = match[2]
		}
		long, short, takesValue, ok := parseSpec(spec)
		if !ok {
			continue
		}

		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			nextTrimmed := strings.TrimSpace(next)
			if nextTrimmed == "" {
				continue
			}
			if hasIndent(next) && strings.HasPrefix(nextTrimmed, "-") {
				break
			}
			if !hasIndent(next) {
				break
			}
			if description != "" {
				description += " "
			}
			description += nextTrimmed
		}

		options = appendOrMerge(options, Option{
			Long:        long,
			Short:       short,
			Description: strings.Join(strings.Fields(description), " "),
			TakesValue:  takesValue,
			Source:      "man page",
		})
	}
	return dedupeOptions(options)
}

func hasIndent(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

func parseSpec(spec string) (long, short string, takesValue, ok bool) {
	parts := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	for i := 0; i < len(parts); i++ {
		part := strings.Trim(parts[i], "(),")
		if part == "" {
			continue
		}
		if strings.HasPrefix(part, "--") {
			flag := part
			optional := strings.Contains(flag, "[=")
			if eq := strings.Index(flag, "="); eq >= 0 {
				flag = flag[:eq]
				if !optional {
					takesValue = true
				}
			}
			if long == "" {
				long = strings.TrimRight(flag, ",[]")
			}
			ok = true
			if !optional && i+1 < len(parts) && !strings.HasPrefix(parts[i+1], "-") && takesValue == false {
				takesValue = true
			}
			continue
		}
		if strings.HasPrefix(part, "-") && len(part) >= 2 {
			if short == "" {
				short = part[:2]
			}
			ok = true
			if i+1 < len(parts) && !strings.HasPrefix(parts[i+1], "-") {
				takesValue = true
			}
		}
	}
	return long, short, takesValue, ok
}

func appendOrMerge(options []Option, option Option) []Option {
	for i := range options {
		if sameOption(options[i], option) {
			if options[i].Description == "" {
				options[i].Description = option.Description
			}
			if options[i].Long == "" {
				options[i].Long = option.Long
			}
			if options[i].Short == "" {
				options[i].Short = option.Short
			}
			return options
		}
	}
	return append(options, option)
}

func sameOption(a, b Option) bool {
	if a.Long != "" && a.Long == b.Long {
		return true
	}
	if a.Short != "" && a.Short == b.Short {
		return true
	}
	return false
}

func dedupeOptions(options []Option) []Option {
	seen := make(map[string]bool, len(options))
	out := options[:0]
	for _, option := range options {
		key := option.Long
		if key == "" {
			key = option.Short
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, option)
	}
	return out
}

// ParseFish parses a fish completion file.
func ParseFish(text string) []Option {
	var options []Option
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, "complete") {
			continue
		}
		long := fishArg(line, `(?:^|\s)(?:-l|--long-option)[ =]([A-Za-z0-9][A-Za-z0-9-]*)`)
		short := fishArg(line, `(?:^|\s)(?:-s|--short-option)[ =](\S)`)
		description := fishQuotedArg(line, `(?:^|\s)(?:-d|--description)[ =](?:'([^']*)'|"([^"]*)")`)
		takesValue := regexp.MustCompile(`(?:^|\s)(?:-r|--require-parameter)(?:\s|$)`).MatchString(line)
		if long == "" && short == "" {
			continue
		}
		if long != "" {
			long = "--" + long
		}
		if short != "" {
			short = "-" + short
		}
		options = appendOrMerge(options, Option{
			Long:        long,
			Short:       short,
			Description: description,
			TakesValue:  takesValue,
			Source:      "fish completion",
		})
	}
	return dedupeOptions(options)
}

func fishArg(line, pattern string) string {
	match := regexp.MustCompile(pattern).FindStringSubmatch(line)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func fishQuotedArg(line, pattern string) string {
	match := regexp.MustCompile(pattern).FindStringSubmatch(line)
	if len(match) == 0 {
		return ""
	}
	for _, value := range match[1:] {
		if value != "" {
			return value
		}
	}
	return ""
}

var (
	zshFlagRE  = regexp.MustCompile(`(--[A-Za-z0-9][A-Za-z0-9-]*|-[A-Za-z0-9])(?:\[([^\]]*)\])?`)
	bashFlagRE = regexp.MustCompile(`(--[A-Za-z0-9][A-Za-z0-9-]*|-[A-Za-z0-9])\b`)
)

// ParseZsh parses a zsh completion file.
func ParseZsh(text string) []Option {
	var options []Option
	for _, line := range strings.Split(text, "\n") {
		for _, match := range zshFlagRE.FindAllStringSubmatch(line, -1) {
			flag := match[1]
			option := Option{Source: "zsh completion"}
			if strings.HasPrefix(flag, "--") {
				option.Long = flag
			} else {
				option.Short = flag
			}
			if len(match) > 2 {
				option.Description = match[2]
			}
			options = appendOrMerge(options, option)
		}
	}
	return dedupeOptions(options)
}

// ParseBash parses a bash completion file. Bash completion files usually have
// no descriptions, so these options only help when the query names a flag.
func ParseBash(text string) []Option {
	var options []Option
	for _, match := range bashFlagRE.FindAllStringSubmatch(text, -1) {
		flag := match[1]
		option := Option{Source: "bash completion"}
		if strings.HasPrefix(flag, "--") {
			option.Long = flag
		} else {
			option.Short = flag
		}
		options = appendOrMerge(options, option)
	}
	return dedupeOptions(options)
}

func lookupCompletions(base string) (*Docs, error) {
	var options []Option
	var sources []string
	for _, path := range completionFiles(base) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var parsed []Option
		switch {
		case strings.HasSuffix(path, ".fish"):
			parsed = ParseFish(string(data))
		case strings.HasSuffix(path, ".bash") || strings.Contains(path, "bash-completion"):
			parsed = ParseBash(string(data))
		case filepath.Base(path)[0] == '_':
			parsed = ParseZsh(string(data))
		default:
			parsed = ParseBash(string(data))
		}
		if len(parsed) > 0 {
			sources = append(sources, path)
			for _, option := range parsed {
				options = appendOrMerge(options, option)
			}
		}
	}
	if len(options) == 0 {
		return nil, ErrNotFound
	}
	return &Docs{Name: base, Options: dedupeOptions(options), Sources: sources}, nil
}

func completionFiles(base string) []string {
	home, _ := os.UserHomeDir()
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}

	candidates := []string{
		filepath.Join(dataHome, "fish", "vendor_completions.d", base+".fish"),
		filepath.Join(configHome, "fish", "completions", base+".fish"),
		filepath.Join(home, ".config", "fish", "completions", base+".fish"),
		"/usr/share/fish/vendor_completions.d/" + base + ".fish",
		"/usr/local/share/fish/vendor_completions.d/" + base + ".fish",
		filepath.Join(dataHome, "bash-completion", "completions", base),
		filepath.Join(home, ".local", "share", "bash-completion", "completions", base),
		"/usr/share/bash-completion/completions/" + base,
		"/etc/bash_completion.d/" + base,
		filepath.Join(dataHome, "zsh", "site-functions", "_"+base),
		filepath.Join(home, ".zsh", "completions", "_"+base),
		"/usr/share/zsh/site-functions/_" + base,
		"/usr/local/share/zsh/site-functions/_" + base,
	}

	seen := make(map[string]bool)
	var out []string
	for _, path := range candidates {
		if seen[path] {
			continue
		}
		seen[path] = true
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			out = append(out, path)
		}
	}
	return out
}

// FormatOption renders an option for diagnostics.
func FormatOption(option Option) string {
	if option.Long != "" {
		return fmt.Sprintf("%s (%s)", option.Long, option.Source)
	}
	return fmt.Sprintf("%s (%s)", option.Short, option.Source)
}
