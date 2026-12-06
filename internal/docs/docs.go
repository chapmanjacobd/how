// Package docs reads locally installed man pages and shell completion files.
// It is used only as a grounded vocabulary for command composition: every
// option it returns was found in local documentation.
package docs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chapmanjacobd/how/internal/xdg"
)

// ErrNotFound means no usable local documentation was found.
var ErrNotFound = errors.New("no local documentation found")

// Option is one documented command-line option.
type Option struct {
	Long        string
	Short       string
	Description string
	TakesValue  bool
}

// Docs is the option vocabulary for one command.
type Docs struct {
	Name           string
	Options        []Option
	FromCompletion bool
}

// Lookup finds documentation for base, optionally qualified by sub.
func Lookup(ctx context.Context, paths xdg.Paths, base, sub string) (*Docs, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	base = strings.TrimSpace(base)
	if base == "" || strings.ContainsAny(base, `/\`) {
		return nil, ErrNotFound
	}

	names := []string{base}
	if sub != "" && looksLikeSubcommand(sub) {
		names = []string{base + "-" + sub, base}
	}

	for _, name := range names {
		doc, err := lookupMan(ctx, name)
		if err == nil && len(doc.Options) > 0 {
			return doc, nil
		}
	}

	for _, name := range names {
		if doc, err := lookupCompletions(paths, name); err == nil && len(doc.Options) > 0 {
			return doc, nil
		}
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
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

func lookupMan(ctx context.Context, name string) (*Docs, error) {
	if manPath(ctx, name) == "" {
		return nil, ErrNotFound
	}
	text, err := renderMan(ctx, name)
	if err != nil {
		return nil, err
	}
	options := ParseMan(text)
	if len(options) == 0 {
		return nil, ErrNotFound
	}
	return &Docs{Name: name, Options: options}, nil
}

func manPath(ctx context.Context, name string) string {
	path, err := exec.LookPath("man")
	if err != nil {
		return ""
	}
	cmd := exec.CommandContext(ctx, path, "-w", name)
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

func renderMan(ctx context.Context, name string) (string, error) {
	path, err := exec.LookPath("man")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, "-P", "cat", name)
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
			if !optional && i+1 < len(parts) && !strings.HasPrefix(parts[i+1], "-") && !takesValue {
				takesValue = true
			}
			continue
		}
		if strings.HasPrefix(part, "-") && len(part) >= 2 {
			if short == "" {
				short = part[:2]
			}
			ok = true
			if len(part) > 2 {
				// A short option with an attached argument, such as -Olevel.
				takesValue = true
			} else if i+1 < len(parts) && !strings.HasPrefix(parts[i+1], "-") {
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
		for _, match := range zshFlagRE.FindAllStringSubmatchIndex(line, -1) {
			flag := line[match[2]:match[3]]
			option := Option{}
			if strings.HasPrefix(flag, "--") {
				option.Long = flag
			} else {
				option.Short = flag
			}
			if match[4] >= 0 {
				option.Description = line[match[4]:match[5]]
			}
			rest := strings.TrimLeft(line[match[1]:], " \t")
			if strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, "=") {
				option.TakesValue = true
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
		option := Option{}
		if strings.HasPrefix(flag, "--") {
			option.Long = flag
		} else {
			option.Short = flag
		}
		options = appendOrMerge(options, option)
	}
	return dedupeOptions(options)
}

func lookupCompletions(paths xdg.Paths, base string) (*Docs, error) {
	var options []Option
	for _, path := range completionFiles(paths, base) {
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
			for _, option := range parsed {
				options = appendOrMerge(options, option)
			}
		}
	}
	if len(options) == 0 {
		return nil, ErrNotFound
	}
	return &Docs{Name: base, Options: dedupeOptions(options), FromCompletion: true}, nil
}

func completionFiles(paths xdg.Paths, base string) []string {
	candidates := []string{
		filepath.Join(paths.DataHome, "fish", "vendor_completions.d", base+".fish"),
		filepath.Join(paths.ConfigHome, "fish", "completions", base+".fish"),
		"/usr/share/fish/vendor_completions.d/" + base + ".fish",
		"/usr/local/share/fish/vendor_completions.d/" + base + ".fish",
		filepath.Join(paths.DataHome, "bash-completion", "completions", base),
		"/usr/share/bash-completion/completions/" + base,
		"/etc/bash_completion.d/" + base,
		filepath.Join(paths.DataHome, "zsh", "site-functions", "_"+base),
		"/usr/share/zsh/site-functions/_" + base,
		"/usr/local/share/zsh/site-functions/_" + base,
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, ".zsh", "completions", "_"+base))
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
