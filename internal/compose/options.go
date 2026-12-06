package compose

import (
	"context"
	"regexp"
	"strings"

	"github.com/chapmanjacobd/how/internal/docs"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// optionTarget is one requested modifier and the words to look for in local
// documentation. Descriptions are matched only for curated cues; modifier
// words after "with"/"including"/"and" are matched against flag names only.
type optionTarget struct {
	words        []string
	descriptions bool
}

func optionAugment(ctx context.Context, paths xdg.Paths, query, command string) (string, bool) {
	targets := optionTargets(query)
	if len(targets) == 0 {
		return "", false
	}
	path := parseCommandPath(command)
	if path.base == "" {
		return "", false
	}

	doc, err := docs.Lookup(ctx, paths, path.base, path.sub)
	if err != nil || doc == nil {
		return "", false
	}
	insertAt := path.baseEnd
	if path.sub != "" && (doc.Name == path.base+"-"+path.sub || doc.FromCompletion) {
		// Completion files generally describe the command family and list
		// options for its subcommands. Insert after the subcommand so
		// "git log --graph" does not become "git --graph log".
		insertAt = path.subEnd
	}
	return applyOptions(command, insertAt, targets, doc)
}

func applyOptions(command string, insertAt int, targets []optionTarget, doc *docs.Docs) (string, bool) {
	if doc == nil || insertAt < 0 || insertAt > len(command) {
		return "", false
	}

	var picked []docs.Option
	for _, target := range targets {
		if len(picked) >= 2 {
			break
		}
		best := docs.Option{}
		bestScore := 0
		useDescriptions := target.descriptions
		if useDescriptions {
			for _, word := range target.words {
				if optionNameExists(doc.Options, word) {
					// If the documentation has an exact flag for this word,
					// do not fall back to another flag whose description
					// merely mentions it (for example --debug mentioning
					// --follow).
					useDescriptions = false
					break
				}
			}
		}
		for _, option := range doc.Options {
			if option.TakesValue || flagPresent(command, option) || optionPicked(picked, option) {
				continue
			}
			score := 0
			for _, word := range target.words {
				if flagNameMatches(option, word) {
					score += 4
				}
				if useDescriptions && descriptionMatches(option.Description, word) {
					score++
				}
			}
			if score > bestScore {
				best = option
				bestScore = score
			}
		}
		if bestScore > 0 {
			picked = append(picked, best)
		}
	}
	if len(picked) == 0 {
		return "", false
	}

	flags := make([]string, 0, len(picked))
	for _, option := range picked {
		if option.Long != "" {
			flags = append(flags, option.Long)
		} else if option.Short != "" {
			flags = append(flags, option.Short)
		}
	}
	if len(flags) == 0 {
		return "", false
	}
	insertion := " " + strings.Join(flags, " ")
	return command[:insertAt] + insertion + command[insertAt:], true
}

func flagNameMatches(option docs.Option, word string) bool {
	word = strings.Trim(word, "-")
	long := strings.TrimPrefix(option.Long, "--")
	short := strings.TrimPrefix(option.Short, "-")
	return word == long || word == short
}

func optionNameExists(options []docs.Option, word string) bool {
	for _, option := range options {
		if flagNameMatches(option, word) {
			return true
		}
	}
	return false
}

func descriptionMatches(description, word string) bool {
	word = strings.ToLower(strings.Trim(word, "-"))
	for _, candidate := range splitWords(description) {
		if candidate == word {
			return true
		}
		if len(word) >= 4 && strings.HasPrefix(candidate, word) &&
			isInflection(strings.TrimPrefix(candidate, word)) {
			return true
		}
	}
	return false
}

func isInflection(suffix string) bool {
	switch suffix {
	case "", "s", "es", "d", "ed", "ly", "ing", "ness":
		return true
	}
	return false
}

func flagPresent(command string, option docs.Option) bool {
	for _, token := range scanTokens(firstSegment(command)) {
		if option.Long != "" && (token.text == option.Long || strings.HasPrefix(token.text, option.Long+"=")) {
			return true
		}
		if option.Short == "" {
			continue
		}
		if token.text == option.Short {
			return true
		}
		if len(token.text) > 2 && strings.HasPrefix(token.text, "-") && !strings.HasPrefix(token.text, "--") {
			if strings.ContainsRune(token.text[1:], rune(option.Short[1])) {
				return true
			}
		}
	}
	return false
}

func optionPicked(picked []docs.Option, option docs.Option) bool {
	for _, current := range picked {
		if current.Long != "" && current.Long == option.Long {
			return true
		}
		if current.Short != "" && current.Short == option.Short {
			return true
		}
	}
	return false
}

func optionTargets(query string) []optionTarget {
	words := splitWords(query)
	lower := strings.ToLower(query)
	var targets []optionTarget
	seen := make(map[string]bool)

	add := func(words []string, descriptions bool) {
		for _, word := range words {
			word = strings.ToLower(strings.Trim(word, "-"))
			if word == "" || seen[word] {
				continue
			}
			seen[word] = true
			targets = append(targets, optionTarget{words: []string{word}, descriptions: descriptions})
		}
	}
	addMany := func(words []string) {
		var missing []string
		for _, word := range words {
			key := strings.ToLower(strings.Trim(word, "-"))
			if key != "" && !seen[key] {
				missing = append(missing, key)
			}
		}
		if len(missing) == 0 {
			return
		}
		targets = append(targets, optionTarget{words: missing, descriptions: true})
		for _, word := range missing {
			seen[word] = true
		}
	}

	for _, match := range explicitFlagRE.FindAllStringSubmatch(query, -1) {
		add([]string{match[1]}, false)
	}
	for _, phrase := range optionPhrases {
		if strings.Contains(lower, phrase.phrase) {
			addMany(phrase.targets)
		}
	}
	for _, cue := range optionCues {
		for _, word := range cue.words {
			if contains(words, word) {
				addMany(cue.targets)
				break
			}
		}
	}
	for i, word := range words {
		if word != "with" && word != "including" && word != "using" && word != "and" {
			continue
		}
		for j := i + 1; j < len(words); j++ {
			next := words[j]
			if next == "with" || next == "including" || next == "using" {
				break
			}
			if next == "and" || optionStopWords[next] {
				continue
			}
			add([]string{next}, false)
		}
	}
	return targets
}

var explicitFlagRE = regexp.MustCompile(`(?:^|\s)(--[A-Za-z0-9][A-Za-z0-9-]*|-[A-Za-z0-9])(?:\s|$)`)

var optionCues = []struct {
	words   []string
	targets []string
}{
	{[]string{"recursive", "recursively"}, []string{"recursive"}},
	{[]string{"force", "forced", "forcefully"}, []string{"force"}},
	{[]string{"quiet", "quietly"}, []string{"quiet"}},
	{[]string{"silent", "silently"}, []string{"silent", "quiet"}},
	{[]string{"verbose", "verbosely"}, []string{"verbose"}},
	{[]string{"follow"}, []string{"follow"}},
	{[]string{"hidden"}, []string{"hidden", "all"}},
	{[]string{"human", "readable"}, []string{"human-readable"}},
	{[]string{"preserve", "preserving"}, []string{"preserve"}},
	{[]string{"interactive"}, []string{"interactive"}},
	{[]string{"background"}, []string{"background"}},
	{[]string{"detached"}, []string{"detach", "background"}},
	{[]string{"reverse"}, []string{"reverse"}},
	{[]string{"unique"}, []string{"unique"}},
	{[]string{"graph"}, []string{"graph"}},
	{[]string{"decorate"}, []string{"decorate"}},
	{[]string{"oneline"}, []string{"oneline"}},
	{[]string{"staged"}, []string{"staged"}},
	{[]string{"cached"}, []string{"cached"}},
	{[]string{"untracked"}, []string{"untracked"}},
	{[]string{"ignored"}, []string{"ignored"}},
	{[]string{"merge"}, []string{"merge"}},
	{[]string{"squash"}, []string{"squash"}},
	{[]string{"amend"}, []string{"amend"}},
	{[]string{"full"}, []string{"no-trunc"}},
	{[]string{"untruncated"}, []string{"no-trunc"}},
}

var optionPhrases = []struct {
	phrase  string
	targets []string
}{
	{"dry run", []string{"dry-run"}},
	{"dry-run", []string{"dry-run"}},
	{"human readable", []string{"human-readable"}},
	{"human-readable", []string{"human-readable"}},
	{"no truncate", []string{"no-trunc"}},
	{"no-trunc", []string{"no-trunc"}},
	{"without truncating", []string{"no-trunc"}},
	{"not truncate", []string{"no-trunc"}},
	{"including hidden", []string{"all", "hidden"}},
	{"including stopped", []string{"all"}},
	{"show all", []string{"all"}},
}

var optionStopWords = map[string]bool{
	"with": true, "including": true, "and": true, "using": true,
	"in": true, "on": true, "to": true, "from": true, "for": true,
	"the": true, "a": true, "an": true, "of": true, "it": true,
	"them": true, "their": true, "that": true, "this": true,
	"which": true, "show": true, "showing": true, "list": true,
	"listing": true, "display": true, "displaying": true,
	"include": true,
}

var (
	commandSeparators = []string{"|", "&&", "||", ";", ">"}
)

type commandPath struct {
	base    string
	sub     string
	baseEnd int
	subEnd  int
}

func parseCommandPath(command string) commandPath {
	segment := firstSegment(command)
	tokens := scanTokens(segment)
	if len(tokens) == 0 {
		return commandPath{}
	}
	path := commandPath{base: tokens[0].text, baseEnd: tokens[0].end}
	if len(tokens) > 1 && !strings.HasPrefix(tokens[1].text, "-") {
		path.sub = tokens[1].text
		path.subEnd = tokens[1].end
	}
	return path
}

func firstSegment(command string) string {
	quote := byte(0)
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case quote == '"':
			if c == '\\' && i+1 < len(command) {
				i++
			} else if c == '"' {
				quote = 0
			}
		case c == '\\' && i+1 < len(command):
			i++
		case c == '\'' || c == '"':
			quote = c
		default:
			for _, separator := range commandSeparators {
				if strings.HasPrefix(command[i:], separator) {
					return command[:i]
				}
			}
		}
	}
	return command
}

type shellToken struct {
	text       string
	start, end int
}

func scanTokens(command string) []shellToken {
	var tokens []shellToken
	i := 0
	for i < len(command) {
		for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
			i++
		}
		if i >= len(command) {
			break
		}
		start := i
		quote := byte(0)
		for i < len(command) {
			c := command[i]
			if quote != 0 {
				if c == '\\' && quote == '"' && i+1 < len(command) {
					i += 2
					continue
				}
				if c == quote {
					quote = 0
				}
				i++
				continue
			}
			if c == '\'' || c == '"' {
				quote = c
				i++
				continue
			}
			if c == ' ' || c == '\t' {
				break
			}
			if c == '\\' && i+1 < len(command) {
				i += 2
				continue
			}
			i++
		}
		tokens = append(tokens, shellToken{text: command[start:i], start: start, end: i})
	}
	return tokens
}
