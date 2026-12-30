// Package explain maps flags from a command invocation to local
// documentation.
package explain

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/chapmanjacobd/how/internal/docs"
)

// Command is one parsed command invocation. Base is the program name, Sub is
// an optional subcommand before the first flag, and Args contains the remaining
// command-line tokens.
type Command struct {
	Base string
	Sub  string
	Args []string
}

// Flag is one requested flag and its explanation from local documentation.
type Flag struct {
	// Name is the flag spelling to print, including documented aliases such
	// as "-F, --quit-if-one-screen".
	Name string
	// Description is the documented explanation. It is empty when local
	// documentation lists the flag without a description.
	Description string
	// Documented reports whether the flag appears in local documentation.
	Documented bool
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
	if len(args) > 0 && args[0] != "--" && !strings.HasPrefix(args[0], "-") {
		cmd.Sub = args[0]
		args = args[1:]
	}
	cmd.Args = args
	return cmd, nil
}

// Resolve explains the flags in cmd using options from local documentation.
// When the invocation contains no flags, Resolve returns every documented
// option in documentation order.
func Resolve(cmd Command, options []docs.Option) []Flag {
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
	if len(r.flags) == 0 {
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
		Name:        optionName(option),
		Description: option.Description,
		Documented:  true,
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
