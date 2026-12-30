// Package explain maps flags from a command invocation to local
// documentation.
package explain

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chapmanjacobd/how/internal/docs"
	"mvdan.cc/sh/v3/syntax"
)

// Command is one parsed command invocation. Base is the program name, Sub is
// an optional subcommand before the first flag, and Args contains the remaining
// command-line tokens.
type Command struct {
	Base string
	Sub  string
	Args []string
}

// Name returns the command name used to label explanations and JSON output.
func (c Command) Name() string {
	if c.Sub != "" {
		return c.Base + " " + c.Sub
	}
	return c.Base
}

// Flag is one requested flag and its explanation from local documentation.
type Flag struct {
	// Name is the flag spelling, including documented aliases such as
	// "-F, --quit-if-one-screen".
	Name string `json:"name"`
	// Description is the documented explanation. It is empty when local
	// documentation lists the flag without a description.
	Description string `json:"description"`
	// Documented reports whether the flag appears in local documentation.
	Documented bool `json:"documented"`
	// TakesValue reports whether the flag requires an argument.
	TakesValue bool `json:"takes_value,omitempty"`
	// OptionalValue reports whether an argument is optional, such as in
	// --color[=WHEN].
	OptionalValue bool `json:"optional_value,omitempty"`
	// ValueName is the documented name of the flag's argument.
	ValueName string `json:"value_name,omitempty"`
	// Values holds a closed set of documented choices for the argument.
	Values []string `json:"values,omitempty"`
	// ValueKind identifies a typed argument such as file, directory, or host.
	ValueKind string `json:"value_kind,omitempty"`
}

// CommandExplanation groups the flag explanations for one command.
type CommandExplanation struct {
	Command string `json:"command"`
	Flags   []Flag `json:"flags"`
}

// ParseCommand splits a command invocation such as ["less", "-FSRX"] into the
// command name, optional subcommand, and remaining arguments.
func ParseCommand(args []string) (Command, error) {
	for len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return Command{}, errors.New("missing command name")
	}
	if strings.HasPrefix(args[0], "-") || args[0] == "" {
		return Command{}, errors.New("expected a command name before flags")
	}
	cmd := Command{Base: filepath.Base(args[0])}
	args = args[1:]
	if len(args) > 0 && isSubcommandToken(args[0]) {
		cmd.Sub = args[0]
		args = args[1:]
	}
	if len(args) > 0 {
		cmd.Args = args
	}
	return cmd, nil
}

func isSubcommandToken(token string) bool {
	if token == "" || token == "--" || strings.HasPrefix(token, "-") {
		return false
	}
	if strings.HasPrefix(token, ".") || strings.HasPrefix(token, "~") || strings.ContainsAny(token, `/\{}`) {
		return false
	}
	for _, r := range token {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// ParseInvocation parses either direct command arguments such as
// ["less", "-FSRX"] or a quoted shell command line or pipeline.
func ParseInvocation(args []string) ([]Command, error) {
	for len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return nil, errors.New("missing command name")
	}
	if len(args) == 1 || hasShellOperator(args) {
		return ParseCommandLine(strings.Join(args, " "))
	}
	cmd, err := ParseCommand(args)
	if err != nil {
		return nil, err
	}
	return []Command{cmd}, nil
}

func hasShellOperator(args []string) bool {
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "|", "||", "&&", ";", "&", ">", ">>", "<", "<<":
			return true
		}
		if strings.ContainsAny(arg, "\r\n") {
			return true
		}
	}
	return false
}

// ParseCommandLine parses a shell command line, including pipelines, compound
// commands, and command substitutions, and returns each command invocation in
// source order.
func ParseCommandLine(line string) ([]Command, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, errors.New("missing command name")
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(line), "")
	if err != nil {
		return nil, err
	}
	var commands []Command
	syntax.Walk(file, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		words := make([]string, 0, len(call.Args))
		for _, arg := range call.Args {
			words = append(words, wordText(arg))
		}
		cmd, err := ParseCommand(words)
		if err == nil {
			commands = append(commands, cmd)
		}
		return true
	})
	if len(commands) == 0 {
		return nil, errors.New("no command found")
	}
	return commands, nil
}

func wordText(word *syntax.Word) string {
	var b strings.Builder
	for _, part := range word.Parts {
		writeWordPart(&b, part)
	}
	return b.String()
}

func writeWordPart(b *strings.Builder, part syntax.WordPart) {
	switch p := part.(type) {
	case *syntax.Lit:
		b.WriteString(p.Value)
	case *syntax.SglQuoted:
		b.WriteString(p.Value)
	case *syntax.DblQuoted:
		for _, nested := range p.Parts {
			writeWordPart(b, nested)
		}
	case *syntax.ParamExp:
		b.WriteString("$")
		if !p.Short {
			b.WriteString("{")
		}
		if p.Param != nil {
			b.WriteString(p.Param.Value)
		}
		if !p.Short {
			b.WriteString("}")
		}
	case *syntax.ExtGlob:
		if p.Pattern != nil {
			b.WriteString(p.Pattern.Value)
		}
	}
}

// Resolve explains the flags in cmd using options from local documentation.
// When the invocation contains no flags, Resolve returns every documented
// option in documentation order.
func Resolve(cmd Command, options []docs.Option) []Flag {
	return resolve(cmd, options, true)
}

// ResolvePresent explains only the flags present in cmd. Unlike Resolve, it
// does not list every documented option when the invocation has no flags.
func ResolvePresent(cmd Command, options []docs.Option) []Flag {
	return resolve(cmd, options, false)
}

func resolve(cmd Command, options []docs.Option, allWhenEmpty bool) []Flag {
	r := resolver{
		byLongExact: make(map[string]*docs.Option, len(options)),
		byLongFold:  make(map[string]*docs.Option, len(options)),
		byShort:     make(map[string]*docs.Option, len(options)),
		seenOption:  make(map[*docs.Option]bool, len(options)),
		seenName:    make(map[string]bool, len(options)),
	}
	for i := range options {
		option := &options[i]
		if option.Long != "" {
			r.byLongExact[option.Long] = option
			lower := strings.ToLower(option.Long)
			if _, exists := r.byLongFold[lower]; !exists {
				r.byLongFold[lower] = option
			}
		}
		if option.Short != "" {
			if _, exists := r.byShort[option.Short]; !exists {
				r.byShort[option.Short] = option
			}
		}
	}

	r.scan(cmd.Args)
	if allWhenEmpty && len(r.flags) == 0 {
		for i := range options {
			r.addOption(&options[i], optionName(&options[i]))
		}
	}
	return r.flags
}

type resolver struct {
	byLongExact map[string]*docs.Option
	byLongFold  map[string]*docs.Option
	byShort     map[string]*docs.Option
	seenOption  map[*docs.Option]bool
	seenName    map[string]bool
	flags       []Flag
}

func (r *resolver) scan(args []string) {
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "--" {
			return
		}
		if token == "-" || !strings.HasPrefix(token, "-") {
			continue
		}
		if strings.HasPrefix(token, "--") {
			name := token
			attached := false
			if eq := strings.IndexByte(token, '='); eq >= 0 {
				name = token[:eq]
				attached = true
			}
			option := r.lookupLong(name)
			r.addOption(option, name)
			if option != nil && option.TakesValue && !attached {
				i++
			}
			continue
		}

		// Commands such as find document single-dash long options like -path.
		if option := r.lookupLong(token); option != nil {
			r.addOption(option, token)
			if option.TakesValue {
				i++
			}
			continue
		}
		if len(token) == 2 {
			option := r.byShort[token]
			r.addOption(option, token)
			if option != nil && option.TakesValue {
				i++
			}
			continue
		}

		runes := []rune(token[1:])
		for j, char := range runes {
			short := "-" + string(char)
			option := r.byShort[short]
			r.addOption(option, short)
			if option != nil && option.TakesValue {
				if j == len(runes)-1 {
					i++
				}
				break
			}
		}
	}
}

func (r *resolver) lookupLong(name string) *docs.Option {
	if option, ok := r.byLongExact[name]; ok {
		return option
	}
	return r.byLongFold[strings.ToLower(name)]
}

func (r *resolver) addOption(option *docs.Option, fallback string) {
	if option == nil {
		if !r.seenName[fallback] {
			r.seenName[fallback] = true
			r.flags = append(r.flags, Flag{Name: fallback})
		}
		return
	}
	if r.seenOption[option] {
		return
	}
	r.seenOption[option] = true
	r.flags = append(r.flags, Flag{
		Name:          optionName(option),
		Description:   option.Description,
		Documented:    true,
		TakesValue:    option.TakesValue,
		OptionalValue: option.OptionalValue,
		ValueName:     option.ValueName,
		Values:        append([]string(nil), option.Values...),
		ValueKind:     option.ValueKind,
	})
}

func optionName(option *docs.Option) string {
	switch {
	case option.Short != "" && option.Long != "" && option.Long != option.Short:
		return option.Short + ", " + option.Long
	case option.Short != "":
		return option.Short
	default:
		return option.Long
	}
}

// Label returns the flag name with its documented argument placeholder.
func (f Flag) Label() string {
	if !f.TakesValue && !f.OptionalValue {
		return f.Name
	}
	value := f.ValueName
	if value == "" {
		if f.ValueKind != "" {
			value = "<" + f.ValueKind + ">"
		} else {
			value = "VALUE"
		}
	}
	if f.OptionalValue {
		return f.Name + "[=" + value + "]"
	}
	return f.Name + "=" + value
}

// Line renders one flag as a single "flag: explanation" line.
func (f Flag) Line(brief bool) string {
	description := f.Description
	if brief {
		description = FirstSentence(description)
	}
	if !f.Documented {
		return f.Label() + ": no local documentation found"
	}
	for _, detail := range f.details() {
		if description == "" {
			description = "(" + detail + ")"
		} else {
			description += " (" + detail + ")"
		}
	}
	if description == "" {
		description = "no description in local documentation"
	}
	return f.Label() + ": " + description
}

func (f Flag) details() []string {
	var details []string
	if len(f.Values) > 0 {
		details = append(details, "choices: "+strings.Join(f.Values, ", "))
	}
	if f.ValueKind != "" {
		details = append(details, "accepts: "+f.ValueKind)
	}
	return details
}

// FirstSentence returns the first sentence of text, preserving abbreviations
// such as e.g. and i.e.
func FirstSentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	for i := 0; i < len(text); i++ {
		if text[i] != '.' && text[i] != '!' && text[i] != '?' {
			continue
		}
		end := i + 1
		if end == len(text) {
			return text
		}
		if !unicode.IsSpace(rune(text[end])) {
			continue
		}
		if text[i] == '.' && isAbbreviation(text[:end]) {
			continue
		}
		rest := strings.TrimLeft(text[end:], " \t\r\n")
		if rest == "" {
			return strings.TrimSpace(text[:end])
		}
		next, _ := utf8.DecodeRuneInString(rest)
		if unicode.IsUpper(next) || unicode.IsDigit(next) || strings.ContainsRune("(\"'`", next) {
			return strings.TrimSpace(text[:end])
		}
	}
	return text
}

func isAbbreviation(prefix string) bool {
	fields := strings.Fields(strings.ToLower(prefix))
	if len(fields) == 0 {
		return false
	}
	last := fields[len(fields)-1]
	switch last {
	case "e.g.", "i.e.", "etc.", "vs.", "cf.", "mr.", "mrs.", "ms.", "dr.", "prof.", "st.", "no.", "fig.":
		return true
	}
	return strings.Count(last, ".") == 1 && strings.TrimSuffix(last, ".") != "" && allDigits(strings.TrimSuffix(last, "."))
}

func allDigits(value string) bool {
	for _, r := range value {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return value != ""
}
