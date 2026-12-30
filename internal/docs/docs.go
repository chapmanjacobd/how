// Package docs reads locally installed man pages, shell completion files, and
// native Windows help when running on Windows.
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
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/chapmanjacobd/how/internal/xdg"
)

// ErrNotFound means no usable local documentation was found.
var ErrNotFound = errors.New("no local documentation found")

// ValueKind describes the sort of value a completion file or man page
// documents. It is used to leave a placeholder instead of guessing a value.
const (
	ValueKindFile      = "file"
	ValueKindDirectory = "directory"
	ValueKindPath      = "path"
	ValueKindUser      = "user"
	ValueKindGroup     = "group"
	ValueKindHost      = "host"
	ValueKindCommand   = "command"
	ValueKindURL       = "url"
	ValueKindPattern   = "pattern"
)

// Option is one documented command-line option.
type Option struct {
	Long        string
	Short       string
	Description string
	// TakesValue is true when the option requires a value. OptionalValue is
	// true for syntax such as --color[=WHEN], where the bare flag is also
	// valid.
	TakesValue    bool
	OptionalValue bool
	// ValueName is the documented name of the value, such as WORD, PATTERN,
	// FILE, or <date>.
	ValueName string
	// Values holds a closed set of documented choices. It is empty when the
	// documentation describes a free-form value.
	Values []string
	// ValueKind identifies a typed value advertised by a completion file or
	// inferred from a man page value name, such as file, directory, user, or
	// host.
	ValueKind string
	// Attached is true for a short option whose value is written directly
	// after it, such as -Olevel.
	Attached bool
}

// Docs is the option vocabulary for one command.
type Docs struct {
	Name           string
	Options        []Option
	FromCompletion bool
}

// Lookup finds documentation for base, optionally qualified by sub. Man pages
// and completion files are both consulted when they are available: man pages
// provide the authoritative option list, and completion files can add typed
// value information and documented choices for those options.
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

	var manDoc *Docs
	for _, name := range names {
		doc, err := lookupMan(ctx, name)
		if err == nil && len(doc.Options) > 0 {
			manDoc = doc
			break
		}
	}

	var windowsDoc *Docs
	var windowsErr error
	if runtime.GOOS == "windows" {
		windowsDoc, windowsErr = lookupWindows(ctx, names)
	}

	completionDoc, completionErr := lookupCompletionsForNames(ctx, paths, names)
	if manDoc != nil {
		mergeCompletionMetadata(manDoc, completionDoc)
		return manDoc, nil
	}
	if windowsDoc != nil {
		mergeCompletionMetadata(windowsDoc, completionDoc)
		return windowsDoc, nil
	}
	if completionDoc != nil && len(completionDoc.Options) > 0 {
		return completionDoc, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if windowsErr != nil && !errors.Is(windowsErr, ErrNotFound) {
		return nil, windowsErr
	}
	if completionErr != nil && !errors.Is(completionErr, ErrNotFound) {
		return nil, completionErr
	}
	return nil, ErrNotFound
}

func lookupCompletionsForNames(ctx context.Context, paths xdg.Paths, names []string) (*Docs, error) {
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if doc, err := lookupCompletions(paths, name); err == nil && len(doc.Options) > 0 {
			return doc, nil
		}
	}
	return nil, ErrNotFound
}

// mergeCompletionMetadata enriches man page options with value information from
// a completion file. It never adds options that the man page does not list, so
// completion files cannot widen the composed command beyond the documented
// option set.
func mergeCompletionMetadata(man, completion *Docs) {
	if man == nil || completion == nil {
		return
	}
	byLong := make(map[string]Option, len(completion.Options))
	byShort := make(map[string]Option, len(completion.Options))
	for _, option := range completion.Options {
		if option.Long != "" {
			byLong[strings.ToLower(option.Long)] = option
		}
		if option.Short != "" {
			byShort[option.Short] = option
		}
	}
	for i := range man.Options {
		option := &man.Options[i]
		var source Option
		found := false
		if option.Long != "" {
			source, found = byLong[strings.ToLower(option.Long)]
		}
		if !found && option.Short != "" {
			source, found = byShort[option.Short]
		}
		if found {
			mergeOption(option, source)
		}
	}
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

// manNoHyphenation is cleared after the first attempt if the local man
// implementation does not support --no-hyphenation. Turning hyphenation off
// keeps documented value lists intact instead of splitting words such as
// "always" across rendered lines.
var manNoHyphenation atomic.Bool

func init() {
	manNoHyphenation.Store(true)
}

func renderMan(ctx context.Context, name string) (string, error) {
	path, err := exec.LookPath("man")
	if err != nil {
		return "", err
	}
	if manNoHyphenation.Load() {
		if out, err := renderManWith(ctx, path, name, "--no-hyphenation"); err == nil {
			return out, nil
		}
		out, err := renderManWith(ctx, path, name)
		if err == nil {
			// The page rendered without the option, so this man
			// implementation does not support it.
			manNoHyphenation.Store(false)
			return out, nil
		}
		return "", err
	}
	return renderManWith(ctx, path, name)
}

func renderManWith(ctx context.Context, path, name string, extra ...string) (string, error) {
	args := append([]string{}, extra...)
	args = append(args, "-P", "cat", name)
	cmd := exec.CommandContext(ctx, path, args...)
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
			description = strings.TrimSpace(match[2])
		}
		info, ok := parseSpec(spec)
		if !ok {
			continue
		}

		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			nextTrimmed := strings.TrimSpace(next)
			if nextTrimmed == "" {
				continue
			}
			if hasIndent(next) && strings.HasPrefix(nextTrimmed, "-") && isOptionStart(nextTrimmed) {
				break
			}
			if !hasIndent(next) {
				break
			}
			description = appendWrappedDescription(description, nextTrimmed)
		}
		description = strings.Join(strings.Fields(description), " ")

		options = appendOrMerge(options, Option{
			Long:          info.long,
			Short:         info.short,
			Description:   description,
			TakesValue:    info.takesValue,
			OptionalValue: info.optional,
			ValueName:     info.valueName,
			Values:        documentedValues(description, info.valueName),
			ValueKind:     ValueKindFromName(info.valueName),
			Attached:      info.attached,
		})
	}
	return dedupeOptions(options)
}

type specInfo struct {
	long, short string
	takesValue  bool
	optional    bool
	valueName   string
	attached    bool
}

func isOptionStart(trimmed string) bool {
	spec := trimmed
	if match := optionLineRE.FindStringSubmatch(trimmed); len(match) == 3 {
		spec = match[1]
	}
	_, ok := parseSpec(spec)
	return ok
}

func parseSpec(spec string) (specInfo, bool) {
	var info specInfo
	parts := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	if len(parts) > 4 {
		// Option specifications have at most a few aliases and one value name.
		// Longer text is usually prose that happens to begin with a flag.
		return info, false
	}
	flagParts := 0
	valueParts := 0
	for i := 0; i < len(parts); i++ {
		part := strings.Trim(parts[i], "(),")
		if part == "" || part == "..." {
			continue
		}
		if flagParts > 0 && (strings.EqualFold(part, "or") || strings.EqualFold(part, "and")) {
			continue
		}
		if strings.HasPrefix(part, "-") {
			if !validFlagSpecPart(part) {
				return specInfo{}, false
			}
			if !strings.HasPrefix(part, "--") && len(part) > 2 {
				switch {
				case validAttachedShortValue(part):
					if flagParts > 0 {
						// A comma-separated list of short flags such as
						// "-fprint0, -fprintf, -ls" is prose, not one option
						// spec.
						return specInfo{}, false
					}
				case validSingleDashLong(part):
					if flagParts > 0 {
						return specInfo{}, false
					}
					if info.long == "" {
						info.long = part
					}
					flagParts++
					if i+1 < len(parts) && isValueNamePart(parts[i+1]) {
						info.valueName = firstNonEmpty(info.valueName, cleanValueName(parts[i+1]))
						if isOptionalSpec(parts[i+1]) {
							info.optional = true
						} else {
							info.takesValue = true
						}
					}
					continue
				default:
					return specInfo{}, false
				}
			}
			flagParts++
			if strings.HasPrefix(part, "--") {
				long, valueName, optional, hasValue := splitLongSpec(part)
				if info.long == "" {
					info.long = long
				}
				if hasValue {
					info.valueName = firstNonEmpty(info.valueName, valueName)
					info.optional = info.optional || optional
					info.takesValue = info.takesValue || !optional
				}
				if !hasValue && i+1 < len(parts) && isValueNamePart(parts[i+1]) {
					info.valueName = firstNonEmpty(info.valueName, cleanValueName(parts[i+1]))
					if isOptionalSpec(parts[i+1]) {
						info.optional = true
					} else {
						info.takesValue = true
					}
				}
				continue
			}
			if info.short == "" {
				info.short = part[:2]
			}
			if len(part) > 2 {
				info.attached = true
				info.takesValue = true
				info.valueName = firstNonEmpty(info.valueName, cleanValueName(part[2:]))
			} else if i+1 < len(parts) && isValueNamePart(parts[i+1]) {
				info.valueName = firstNonEmpty(info.valueName, cleanValueName(parts[i+1]))
				if isOptionalSpec(parts[i+1]) {
					info.optional = true
				} else {
					info.takesValue = true
				}
			}
			continue
		}
		if flagParts == 0 || !isPlausibleValueName(part) {
			return specInfo{}, false
		}
		valueParts++
		if valueParts > 1 {
			return specInfo{}, false
		}
	}
	if flagParts == 0 {
		return specInfo{}, false
	}
	if info.long != "" && !validLongFlagName(info.long) {
		return specInfo{}, false
	}
	if info.short != "" && !validShortFlagName(info.short) {
		return specInfo{}, false
	}
	return info, true
}

func validAttachedShortValue(part string) bool {
	if len(part) <= 2 {
		return true
	}
	first := part[1]
	if first >= 'A' && first <= 'Z' {
		return true
	}
	for _, r := range part[2:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// validSingleDashLong recognizes options such as find's -path and -name. They
// start lowercase and are longer than a normal short flag with an attached
// value such as -j4.
func validSingleDashLong(part string) bool {
	if !strings.HasPrefix(part, "-") || strings.HasPrefix(part, "--") || len(part) <= 2 {
		return false
	}
	first := part[1]
	if first < 'a' || first > 'z' {
		return false
	}
	for _, r := range part[2:] {
		if !isFlagNameRune(r) {
			return false
		}
	}
	return true
}

func validFlagSpecPart(part string) bool {
	if strings.HasPrefix(part, "--") {
		name := part[2:]
		if index := strings.IndexAny(name, "=[<"); index >= 0 {
			name = name[:index]
		}
		if name == "" || strings.HasPrefix(name, "-") {
			return false
		}
		for _, r := range name {
			if !isFlagNameRune(r) {
				return false
			}
		}
		return true
	}
	if strings.HasPrefix(part, "-") && len(part) >= 2 {
		r := rune(part[1])
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}
	return false
}

func isFlagNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '+'
}

func validLongFlagName(name string) bool {
	switch {
	case strings.HasPrefix(name, "--"):
		if len(name) <= 2 {
			return false
		}
		for _, r := range name[2:] {
			if !isFlagNameRune(r) {
				return false
			}
		}
		return true
	case strings.HasPrefix(name, "-"):
		return validSingleDashLong(name)
	}
	return false
}

func validShortFlagName(name string) bool {
	if !strings.HasPrefix(name, "-") || len(name) != 2 {
		return false
	}
	r := rune(name[1])
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

var proseValueWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "of": true,
	"to": true, "in": true, "on": true, "at": true, "by": true, "as": true,
	"is": true, "are": true, "was": true, "were": true, "be": true, "been": true,
	"being": true, "if": true, "it": true, "its": true, "this": true, "that": true,
	"these": true, "those": true, "with": true, "without": true, "from": true,
	"into": true, "for": true, "not": true, "no": true, "all": true, "any": true,
	"each": true, "every": true, "some": true, "more": true, "most": true,
	"less": true, "least": true, "other": true, "another": true, "same": true,
	"such": true, "than": true, "then": true, "when": true, "where": true,
	"which": true, "while": true, "who": true, "whom": true, "whose": true,
	"why": true, "how": true, "you": true, "your": true, "we": true, "our": true,
	"they": true, "them": true, "their": true, "there": true, "here": true,
	"also": true, "only": true, "just": true, "like": true, "use": true,
	"used": true, "uses": true, "using": true, "print": true, "prints": true,
	"show": true, "shows": true, "list": true, "lists": true, "display": true,
	"displays": true, "output": true, "outputs": true, "set": true, "sets": true,
	"get": true, "gets": true, "make": true, "makes": true, "made": true,
	"may": true, "can": true, "will": true, "should": true, "must": true,
	"does": true, "do": true, "did": true, "has": true, "have": true, "had": true,
	"see": true, "etc": true, "e.g.": true, "i.e.": true, "default": true,
	"option": true, "options": true, "argument": true, "arguments": true,
	"value": true, "values": true, "specified": true, "given": true,
	"produces": true, "produce": true, "supported": true, "support": true,
	"supports": true, "respect": true, "following": true, "follow": true,
	"follows": true, "instead": true, "rather": true, "over": true, "under": true,
	"between": true, "within": true, "onto": true, "upon": true, "about": true,
	"above": true, "below": true, "after": true, "before": true, "during": true,
	"through": true, "different": true,
}

func isPlausibleValueName(part string) bool {
	name := strings.Trim(cleanValueName(part), ".,;:")
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	return !proseValueWords[strings.ToLower(name)]
}

// splitLongSpec returns the long option, its value name, and whether that value
// is optional. It handles --flag=VALUE, --flag[=VALUE], --flag=<value>, and
// --flag=[VALUE].
func splitLongSpec(part string) (long, valueName string, optional, hasValue bool) {
	rest := strings.TrimPrefix(part, "--")
	nameEnd := len(rest)
	for i, r := range rest {
		if r == '=' || r == '[' || r == ']' {
			nameEnd = i
			break
		}
	}
	long = "--" + rest[:nameEnd]
	if nameEnd == len(rest) {
		return long, "", false, false
	}
	rest = rest[nameEnd:]
	if strings.HasPrefix(rest, "[") {
		optional = true
		if end := strings.Index(rest, "]"); end >= 0 {
			rest = rest[1:end]
		} else {
			rest = strings.TrimPrefix(rest, "[")
		}
	} else if strings.HasPrefix(rest, "=") {
		rest = strings.TrimPrefix(rest, "=")
		if strings.HasPrefix(rest, "[") {
			optional = true
			if end := strings.Index(rest, "]"); end >= 0 {
				rest = rest[1:end] + rest[end+1:]
			} else {
				rest = rest[1:]
			}
		}
	}
	if optional {
		rest = strings.TrimPrefix(rest, "-")
	}
	valueName = cleanValueName(rest)
	hasValue = valueName != ""
	return long, valueName, optional, hasValue
}

func isValueNamePart(part string) bool {
	part = strings.TrimSpace(part)
	return part != "" && !strings.HasPrefix(part, "-") && isPlausibleValueName(part)
}

func isOptionalSpec(part string) bool {
	part = strings.TrimSpace(part)
	return strings.HasPrefix(part, "[") && strings.HasSuffix(part, "]")
}

func cleanValueName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Trim(name, "=(),[]<>")
	return strings.TrimSpace(name)
}

func firstNonEmpty(current, next string) string {
	if current != "" {
		return current
	}
	return next
}

var choiceStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true,
	"of": true, "to": true, "in": true, "on": true, "for": true,
	"with": true, "from": true, "as": true, "is": true, "are": true,
	"be": true, "can": true, "may": true, "will": true, "should": true,
	"must": true, "not": true, "no": true, "default": true, "defaults": true,
	"e.g.": true, "i.e.": true, "etc": true, "etc.": true,
	"it": true, "we": true, "they": true, "you": true, "your": true,
	"this": true, "that": true, "these": true, "those": true,
	"used": true, "use": true, "given": true, "specified": true,
	"overridden": true, "by": true, "one": true,
}

func documentedValues(description, valueName string) []string {
	if description == "" || valueName == "" {
		return nil
	}
	lowerDescription := strings.ToLower(description)
	name := cleanValueName(valueName)
	lowerName := strings.ToLower(name)
	if lowerName == "" {
		return nil
	}
	index := strings.Index(lowerDescription, lowerName)
	if index < 0 {
		return nil
	}
	rest := description[index+len(lowerName):]
	restLower := strings.ToLower(rest)
	markers := []string{" one of ", " can be one of ", " either ", " can be ", " valid values ", " possible values "}
	if name == strings.ToUpper(name) && name != strings.ToLower(name) {
		// Uppercase placeholders such as WORD are commonly followed by a
		// colon and the documented choices. Lowercase names are too easy to
		// confuse with prose, so they need an explicit list phrase.
		markers = append(markers, ": ")
	}
	for _, marker := range markers {
		if pos := strings.Index(restLower, marker); pos >= 0 {
			candidate := rest[pos+len(marker):]
			if values := parseChoiceList(candidate); len(values) >= 2 {
				return values
			}
		}
	}
	return nil
}

var (
	choiceOrRE       = regexp.MustCompile(`(?i)\s+or\s+`)
	choiceAndRE      = regexp.MustCompile(`(?i)\s+and\s+`)
	choiceSentenceRE = regexp.MustCompile(`\.\s+[A-Z]`)
)

func parseChoiceList(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if index := strings.IndexAny(text, ";\n"); index >= 0 {
		text = text[:index]
	}
	if index := choiceSentenceRE.FindStringIndex(text); index != nil {
		text = text[:index[0]]
	}
	text = choiceOrRE.ReplaceAllString(text, ",")
	text = choiceAndRE.ReplaceAllString(text, ",")
	var values []string
	seen := make(map[string]bool)
	for _, field := range strings.Split(text, ",") {
		value := choiceToken(field)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		values = append(values, value)
		if len(values) > 16 {
			// A long list is more likely to be prose than an enumeration.
			return nil
		}
	}
	if len(values) < 2 {
		return nil
	}
	return values
}

func choiceToken(field string) string {
	field = strings.TrimSpace(field)
	if index := strings.Index(field, "("); index >= 0 {
		field = strings.TrimSpace(field[:index])
	}
	field = strings.Trim(field, `"'[](){}<>.,;:`)
	words := strings.Fields(field)
	if len(words) != 1 {
		// A comma-separated list entry is one token, optionally followed by a
		// parenthetical description. More words mean this is prose.
		return ""
	}
	field = strings.Trim(words[0], `"'[](){}<>.,;:`)
	if !isChoiceToken(field) {
		return ""
	}
	return field
}

func isChoiceToken(value string) bool {
	if value == "" || len(value) > 32 || strings.HasPrefix(value, "-") || strings.HasSuffix(value, "-") {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '+' || r == '.' || r == ':' {
			continue
		}
		return false
	}
	return !choiceStopWords[strings.ToLower(value)]
}

// ValueKindFromName infers a typed value kind from a documented value name
// such as FILE, DIRECTORY, PATTERN, or <date>.
func ValueKindFromName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, token := range strings.FieldsFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		switch token {
		case "file", "files", "filename", "filenames":
			return ValueKindFile
		case "dir", "dirs", "directory", "directories", "folder", "folders":
			return ValueKindDirectory
		case "path", "paths":
			return ValueKindPath
		case "url", "urls", "uri", "uris", "link", "links":
			return ValueKindURL
		case "user", "users", "username", "usernames", "login":
			return ValueKindUser
		case "group", "groups":
			return ValueKindGroup
		case "host", "hosts", "server", "servers", "remote":
			return ValueKindHost
		case "command", "commands", "cmd", "program", "programs":
			return ValueKindCommand
		case "pattern", "patterns", "regex", "regexp", "glob":
			return ValueKindPattern
		}
	}
	return ""
}

func hasIndent(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

// appendWrappedDescription joins two rendered man page lines. Rendered man
// pages break long words with U+2010, so rejoin those instead of leaving a
// stray hyphen in the middle of a documented value.
func appendWrappedDescription(current, next string) string {
	if current == "" {
		return next
	}
	if strings.HasSuffix(current, "\u2010") {
		return strings.TrimSuffix(current, "\u2010") + next
	}
	return current + " " + next
}

func appendOrMerge(options []Option, option Option) []Option {
	for i := range options {
		if sameOption(options[i], option) {
			mergeOption(&options[i], option)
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
		option := Option{
			Long:        long,
			Short:       short,
			Description: description,
			TakesValue:  takesValue,
		}
		if takesValue {
			option.Values = fishCandidates(line)
			option.ValueKind = fishValueKind(line)
		}
		options = appendOrMerge(options, option)
	}
	return dedupeOptions(options)
}

// fishOptionArgs returns the values of each named option in a fish completion
// line. It understands quoted values and the --option=value form.
func fishOptionArgs(line string, names ...string) []string {
	var out []string
	fields := fishFields(line)
	for i := 0; i < len(fields); i++ {
		token := fields[i]
		name := token
		if index := strings.IndexByte(name, '='); index >= 0 {
			name = name[:index]
		}
		if !containsString(names, name) {
			continue
		}
		if index := strings.IndexByte(token, '='); index >= 0 {
			out = append(out, token[index+1:])
			continue
		}
		if i+1 >= len(fields) {
			continue
		}
		out = append(out, fields[i+1])
		i++
	}
	return out
}

func fishFields(line string) []string {
	var fields []string
	var b strings.Builder
	quote := byte(0)
	escaped := false
	started := false
	flush := func() {
		if started {
			fields = append(fields, b.String())
			b.Reset()
			started = false
		}
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			b.WriteByte(c)
			escaped = false
			started = true
			continue
		}
		if c == '\\' && quote != '\'' {
			escaped = true
			started = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				b.WriteByte(c)
			}
			started = true
			continue
		}
		switch c {
		case ' ', '\t':
			flush()
		case '\'', '"':
			quote = c
			started = true
		default:
			b.WriteByte(c)
			started = true
		}
	}
	flush()
	return fields
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func fishCandidates(line string) []string {
	var values []string
	seen := make(map[string]bool)
	for _, arg := range fishOptionArgs(line, "-a", "--arguments") {
		if strings.ContainsAny(arg, "$()") {
			// A command substitution supplies candidates at completion time;
			// it is not a static documented list.
			continue
		}
		for _, field := range strings.Fields(arg) {
			if tab := strings.IndexByte(field, '\t'); tab >= 0 {
				field = field[:tab]
			}
			field = strings.Trim(field, `"'`)
			if !isChoiceToken(field) {
				continue
			}
			key := strings.ToLower(field)
			if seen[key] {
				continue
			}
			seen[key] = true
			values = append(values, field)
		}
	}
	return values
}

func fishValueKind(line string) string {
	raw := strings.ToLower(strings.Join(fishOptionArgs(line, "-a", "--arguments"), " "))
	for _, spec := range []struct {
		name string
		kind string
	}{
		{"__fish_complete_directories", ValueKindDirectory},
		{"__fish_complete_path", ValueKindPath},
		{"__fish_complete_files", ValueKindFile},
		{"__fish_complete_users", ValueKindUser},
		{"__fish_complete_groups", ValueKindGroup},
		{"__fish_complete_hosts", ValueKindHost},
		{"__fish_complete_commands", ValueKindCommand},
		{"__fish_complete_command", ValueKindCommand},
		{"__fish_complete_urls", ValueKindURL},
		{"__fish_complete_pattern", ValueKindPattern},
	} {
		if strings.Contains(raw, spec.name) {
			return spec.kind
		}
	}
	fields := fishFields(line)
	if containsString(fields, "-F") || containsString(fields, "--force-files") {
		return ValueKindFile
	}
	return ""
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
			rest := line[match[1]:]
			applyZshValueSpec(&option, rest)
			options = appendOrMerge(options, option)
		}
	}
	return dedupeOptions(options)
}

func applyZshValueSpec(option *Option, rest string) {
	rest = strings.TrimLeft(rest, " \t")
	rest = strings.TrimPrefix(rest, "=")
	if strings.HasPrefix(rest, "[") {
		if end := strings.Index(rest, "]"); end >= 0 {
			rest = rest[end+1:]
		}
	}
	if !strings.HasPrefix(rest, ":") {
		return
	}
	optional := strings.HasPrefix(rest, "::")
	rest = strings.TrimLeft(rest, ":")
	parts := splitZshSpec(rest)
	if len(parts) == 0 {
		option.TakesValue = !optional
		option.OptionalValue = optional
		return
	}
	if parts[0] != "" {
		option.ValueName = cleanValueName(parts[0])
	}
	if len(parts) >= 2 {
		action := strings.TrimSpace(parts[1])
		option.Values = zshChoices(action)
		option.ValueKind = zshActionKind(action)
	}
	option.TakesValue = !optional
	option.OptionalValue = optional
}

func splitZshSpec(spec string) []string {
	var parts []string
	var b strings.Builder
	depth := 0
	escaped := false
	for _, r := range spec {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		switch r {
		case '\\':
			b.WriteRune(r)
			escaped = true
		case '(', '[':
			depth++
			b.WriteRune(r)
		case ')', ']':
			if depth > 0 {
				depth--
			}
			b.WriteRune(r)
		case ':':
			if depth == 0 {
				parts = append(parts, b.String())
				b.Reset()
				continue
			}
			b.WriteRune(r)
		case ' ', '\t', '\'', '"':
			if depth == 0 {
				parts = append(parts, b.String())
				return parts
			}
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	parts = append(parts, b.String())
	return parts
}

func zshChoices(action string) []string {
	action = strings.Trim(strings.TrimSpace(action), `"'`)
	if !strings.HasPrefix(action, "(") || !strings.HasSuffix(action, ")") {
		return nil
	}
	fields := strings.Fields(strings.TrimSpace(action[1 : len(action)-1]))
	var values []string
	seen := make(map[string]bool)
	for _, field := range fields {
		field = strings.Trim(field, `"'`)
		if !isChoiceToken(field) {
			continue
		}
		key := strings.ToLower(field)
		if seen[key] {
			continue
		}
		seen[key] = true
		values = append(values, field)
	}
	return values
}

func zshActionKind(action string) string {
	action = strings.ToLower(action)
	switch {
	case strings.Contains(action, "_directories"), strings.Contains(action, "_dirs"):
		return ValueKindDirectory
	case strings.Contains(action, "_files"), strings.Contains(action, "_path_files"):
		return ValueKindFile
	case strings.Contains(action, "_users"):
		return ValueKindUser
	case strings.Contains(action, "_groups"):
		return ValueKindGroup
	case strings.Contains(action, "_hosts"):
		return ValueKindHost
	case strings.Contains(action, "_commands"), strings.Contains(action, "_command_names"):
		return ValueKindCommand
	case strings.Contains(action, "_urls"):
		return ValueKindURL
	case strings.Contains(action, "_regex"), strings.Contains(action, "_pattern"):
		return ValueKindPattern
	}
	return ""
}

func mergeOption(target *Option, source Option) {
	if target.Description == "" {
		target.Description = source.Description
	}
	if target.Long == "" {
		target.Long = source.Long
	}
	if target.Short == "" {
		target.Short = source.Short
	}
	if source.TakesValue {
		target.TakesValue = true
	}
	if target.OptionalValue && source.TakesValue {
		target.OptionalValue = false
	}
	if source.OptionalValue {
		target.OptionalValue = true
	}
	if target.ValueName == "" {
		target.ValueName = source.ValueName
	}
	if target.ValueKind == "" {
		target.ValueKind = source.ValueKind
	}
	if source.Attached {
		target.Attached = true
	}
	target.Values = appendUniqueValues(target.Values, source.Values...)
}

func appendUniqueValues(values []string, more ...string) []string {
	seen := make(map[string]bool, len(values)+len(more))
	for _, value := range values {
		seen[strings.ToLower(value)] = true
	}
	for _, value := range more {
		key := strings.ToLower(value)
		if value == "" || seen[key] {
			continue
		}
		seen[key] = true
		values = append(values, value)
	}
	return values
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
