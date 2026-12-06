package compose

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/chapmanjacobd/how/internal/docs"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// optionTarget is one requested modifier and the words to look for in local
// documentation. Descriptions are matched only for curated cues; modifier
// words after "with"/"including"/"and" are matched against flag names only.
type optionTarget struct {
	words        []string
	descriptions bool
}

func optionAugment(ctx context.Context, paths xdg.Paths, catalog index.DocsCatalog, query, command string) (string, bool) {
	targets := optionTargets(query)
	if len(targets) == 0 {
		return "", false
	}
	path := parseCommandPath(command)
	if path.base == "" {
		return "", false
	}

	doc, ok := lookupDocs(ctx, paths, catalog, path.base, path.sub)
	if !ok {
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

// lookupDocs prefers the catalog captured during index building and falls back
// to rendering local documentation for commands the catalog does not cover.
func lookupDocs(ctx context.Context, paths xdg.Paths, catalog index.DocsCatalog, base, sub string) (index.CommandDocs, bool) {
	return lookupDocsWith(ctx, paths, catalog, base, sub, docs.Lookup)
}

func lookupDocsWith(ctx context.Context, paths xdg.Paths, catalog index.DocsCatalog, base, sub string, lookup func(context.Context, xdg.Paths, string, string) (*docs.Docs, error)) (index.CommandDocs, bool) {
	if catalog != nil {
		if sub != "" {
			if doc, ok := catalog[base+"-"+sub]; ok && len(doc.Flags) > 0 {
				return doc, true
			}
		}
		if doc, ok := catalog[base]; ok && len(doc.Flags) > 0 {
			return doc, true
		}
	}
	doc, err := lookup(ctx, paths, base, sub)
	if err != nil || doc == nil || len(doc.Options) == 0 {
		return index.CommandDocs{}, false
	}
	return commandDocs(doc), true
}

// BuildCatalog captures the documented options for the command families used
// by commands. It is best-effort: commands without local man pages or
// completion files are omitted. Rendering man pages is the dominant cost of an
// index build, so lookups run in parallel and report progress.
func BuildCatalog(ctx context.Context, paths xdg.Paths, commands []string, update func(done, total int), finish func(captured int)) index.DocsCatalog {
	if ctx == nil {
		ctx = context.Background()
	}
	return buildCatalog(ctx, paths, commands, docs.Lookup, update, finish)
}

func buildCatalog(ctx context.Context, paths xdg.Paths, commands []string, lookup func(context.Context, xdg.Paths, string, string) (*docs.Docs, error), update func(done, total int), finish func(captured int)) index.DocsCatalog {
	type ref struct {
		base string
		sub  string
	}
	seen := make(map[string]bool)
	refs := make([]ref, 0, len(commands))
	for _, command := range commands {
		path := parseCommandPath(command)
		if !plausibleBase(path.base) {
			continue
		}
		key := path.base + "\x00" + path.sub
		if seen[key] {
			continue
		}
		seen[key] = true
		refs = append(refs, ref{base: path.base, sub: path.sub})
	}
	if len(refs) == 0 {
		return nil
	}

	workers := runtime.GOMAXPROCS(0)
	if workers > 16 {
		workers = 16
	}
	if workers < 1 {
		workers = 1
	}
	catalog := make(index.DocsCatalog)
	var mu sync.Mutex
	var reportMu sync.Mutex
	done := 0
	total := len(refs)
	report := func() {
		reportMu.Lock()
		done++
		if update != nil {
			update(done, total)
		}
		reportMu.Unlock()
	}
	var wg sync.WaitGroup
	work := make(chan ref)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range work {
				if ctx.Err() != nil {
					return
				}
				doc, err := lookup(ctx, paths, item.base, item.sub)
				if err == nil && doc != nil && len(doc.Options) > 0 {
					converted := commandDocs(doc)
					mu.Lock()
					if _, exists := catalog[converted.Name]; !exists {
						catalog[converted.Name] = converted
					}
					mu.Unlock()
				}
				report()
			}
		}()
	}
send:
	for _, item := range refs {
		select {
		case work <- item:
		case <-ctx.Done():
			break send
		}
	}
	close(work)
	wg.Wait()
	if finish != nil {
		finish(len(catalog))
	}
	if len(catalog) == 0 {
		return nil
	}
	return catalog
}

// commandDocs converts a parsed man page or completion file into the compact
// form stored in the index. Description text is replaced by the cue words it
// matched so that man page prose does not inflate the index.
func commandDocs(doc *docs.Docs) index.CommandDocs {
	flags := make([]index.Flag, 0, len(doc.Options))
	for _, option := range doc.Options {
		flag := index.Flag{
			Long:       option.Long,
			Short:      option.Short,
			TakesValue: option.TakesValue,
		}
		if !option.TakesValue && option.Description != "" {
			for _, word := range descriptionCueWords {
				if descriptionMatches(option.Description, word) {
					flag.Cues = append(flag.Cues, word)
				}
			}
		}
		flags = append(flags, flag)
	}
	return index.CommandDocs{
		Name:           doc.Name,
		FromCompletion: doc.FromCompletion,
		Flags:          flags,
	}
}

func flagDescriptionMatches(flag index.Flag, word string) bool {
	word = strings.ToLower(strings.Trim(word, "-"))
	for _, cue := range flag.Cues {
		if cue == word {
			return true
		}
	}
	return false
}

func plausibleBase(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, `/\{}`) {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') &&
			r != '-' && r != '_' && r != '.' && r != '+' {
			return false
		}
	}
	_, err := exec.LookPath(name)
	return err == nil
}

func applyOptions(command string, insertAt int, targets []optionTarget, doc index.CommandDocs) (string, bool) {
	if len(doc.Flags) == 0 || insertAt < 0 || insertAt > len(command) {
		return "", false
	}

	var picked []index.Flag
	for _, target := range targets {
		if len(picked) >= 2 {
			break
		}
		best := index.Flag{}
		bestScore := 0
		useDescriptions := target.descriptions
		if useDescriptions {
			for _, word := range target.words {
				if optionNameExists(doc.Flags, word) {
					// If the documentation has an exact flag for this word,
					// do not fall back to another flag whose description
					// merely mentions it (for example --debug mentioning
					// --follow).
					useDescriptions = false
					break
				}
			}
		}
		for _, option := range doc.Flags {
			if option.TakesValue || flagPresent(command, option) || optionPicked(picked, option) {
				continue
			}
			score := 0
			for _, word := range target.words {
				if flagNameMatches(option, word) {
					score += 4
				}
				if useDescriptions && flagDescriptionMatches(option, word) {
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

func flagNameMatches(option index.Flag, word string) bool {
	word = strings.Trim(word, "-")
	long := strings.TrimPrefix(option.Long, "--")
	short := strings.TrimPrefix(option.Short, "-")
	return word == long || word == short
}

func optionNameExists(options []index.Flag, word string) bool {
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

func flagPresent(command string, option index.Flag) bool {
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

func optionPicked(picked []index.Flag, option index.Flag) bool {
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

// descriptionCueWords is the fixed vocabulary whose meaning the index
// precomputes against each option description. Only these words ever consult
// documentation prose; modifiers after "with" match flag names directly.
var descriptionCueWords = func() []string {
	seen := make(map[string]bool)
	var words []string
	add := func(targets []string) {
		for _, target := range targets {
			target = strings.ToLower(strings.Trim(target, "-"))
			if target == "" || seen[target] {
				continue
			}
			seen[target] = true
			words = append(words, target)
		}
	}
	for _, cue := range optionCues {
		add(cue.targets)
	}
	for _, phrase := range optionPhrases {
		add(phrase.targets)
	}
	sort.Strings(words)
	return words
}()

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
