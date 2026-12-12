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
	"github.com/chapmanjacobd/how/internal/fill"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/xdg"
)

// optionTarget is one requested modifier and the words to look for in local
// documentation. Descriptions are matched only for curated cues; modifier
// words after "with"/"including"/"and" are matched against flag names only.
type optionTarget struct {
	words        []string
	descriptions bool
	// value is a value supplied explicitly in the query, such as the size in
	// --sort=size.
	value string
	// weak targets participate only in the description-keyword fallback.
	weak bool
}

func optionAugment(ctx context.Context, paths xdg.Paths, catalog index.DocsCatalog, query, command string) (string, bool) {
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

	targets := optionTargets(query)
	targets = append(targets, valueOptionTargets(query, doc)...)
	if generated, ok := applyOptionsForQuery(command, insertAt, query, targets, doc); ok {
		return generated, true
	}
	return applyKeywordOptions(command, insertAt, query, doc)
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
func BuildCatalog(ctx context.Context, paths xdg.Paths, commands []string, update func(done, total int, name string), finish func(captured int)) index.DocsCatalog {
	if ctx == nil {
		ctx = context.Background()
	}
	return buildCatalog(ctx, paths, commands, docs.Lookup, update, finish)
}

func buildCatalog(ctx context.Context, paths xdg.Paths, commands []string, lookup func(context.Context, xdg.Paths, string, string) (*docs.Docs, error), update func(done, total int, name string), finish func(captured int)) index.DocsCatalog {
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
	reportStart := func(name string) {
		reportMu.Lock()
		if update != nil {
			update(done, total, name)
		}
		reportMu.Unlock()
	}
	reportDone := func(name string) {
		reportMu.Lock()
		done++
		if update != nil {
			update(done, total, name)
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
				name := item.base
				if item.sub != "" {
					name += "-" + item.sub
				}
				reportStart(name)
				doc, err := lookup(ctx, paths, item.base, item.sub)
				if err == nil && doc != nil && len(doc.Options) > 0 {
					if doc.Name != "" {
						name = doc.Name
					}
					converted := commandDocs(doc)
					mu.Lock()
					if _, exists := catalog[converted.Name]; !exists {
						catalog[converted.Name] = converted
					}
					mu.Unlock()
				}
				reportDone(name)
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
			ValueName:  option.ValueName,
			Values:     option.Values,
			ValueKind:  option.ValueKind,
			Attached:   option.Attached,
		}
		if !option.TakesValue {
			if !descriptionHasNegation(option.Description) {
				for _, word := range descriptionCueWords {
					if descriptionMatches(option.Description, word) {
						flag.Cues = append(flag.Cues, word)
					}
				}
			}
			flag.Keywords = descriptionKeywords(option.Description)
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
	return plausibleBaseForOS(name, runtime.GOOS)
}

func plausibleBaseForOS(name, goos string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, `/\{}`) {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') &&
			r != '-' && r != '_' && r != '.' && r != '+' {
			return false
		}
	}
	if _, err := exec.LookPath(name); err == nil {
		return true
	}
	if goos != "windows" {
		return false
	}
	return docs.IsPowerShellCommandName(name) || docs.IsCmdBuiltin(name)
}

type selectedFlag struct {
	flag  index.Flag
	value string
}

func applyOptions(command string, insertAt int, targets []optionTarget, doc index.CommandDocs) (string, bool) {
	return applyOptionsForQuery(command, insertAt, "", targets, doc)
}

func applyOptionsForQuery(command string, insertAt int, query string, targets []optionTarget, doc index.CommandDocs) (string, bool) {
	if len(doc.Flags) == 0 || insertAt < 0 || insertAt > len(command) {
		return "", false
	}

	var picked []selectedFlag
	for _, target := range targets {
		if len(picked) >= 2 {
			break
		}
		if target.weak {
			continue
		}
		best := selectedFlag{}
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
			if flagPresent(command, option) || optionPicked(picked, option) {
				continue
			}
			value := ""
			if option.TakesValue || len(option.Values) > 0 || option.ValueKind != "" || option.ValueName != "" {
				found, ok := optionValueFor(option, query, target)
				if !ok {
					if option.TakesValue {
						continue
					}
					// Optional values such as --color[=WHEN] may be omitted.
				} else {
					value = found
				}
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
				best = selectedFlag{flag: option, value: value}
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
	return insertSelected(command, insertAt, picked)
}

func insertSelected(command string, insertAt int, picked []selectedFlag) (string, bool) {
	flags := make([]string, 0, len(picked))
	for _, selected := range picked {
		rendered := renderSelected(selected)
		if rendered != "" {
			flags = append(flags, rendered)
		}
	}
	if len(flags) == 0 {
		return "", false
	}
	insertion := " " + strings.Join(flags, " ")
	return command[:insertAt] + insertion + command[insertAt:], true
}

func renderSelected(selected selectedFlag) string {
	flag := selected.flag
	value := selected.value
	if value == "" {
		if flag.Long != "" {
			return flag.Long
		}
		return flag.Short
	}
	placeholder := isPlaceholderValue(value)
	if flag.Long != "" {
		if strings.HasPrefix(flag.Long, "/") {
			quoted := valueForFlag(flag, value)
			if flag.Attached {
				return flag.Long + ":" + quoted
			}
			return flag.Long + " " + quoted
		}
		if placeholder || !strings.HasPrefix(flag.Long, "--") {
			return flag.Long + " " + valueForFlag(flag, value)
		}
		return flag.Long + "=" + valueForFlag(flag, value)
	}
	if flag.Short != "" {
		if flag.Attached {
			if placeholder {
				return flag.Short + value
			}
			return flag.Short + valueForFlag(flag, value)
		}
		return flag.Short + " " + valueForFlag(flag, value)
	}
	return ""
}

func valueForFlag(flag index.Flag, value string) string {
	if isPlaceholderValue(value) {
		return value
	}
	if strings.HasPrefix(flag.Long, "/") || strings.HasPrefix(flag.Short, "/") {
		return fill.ShellQuoteFor("cmd", value)
	}
	if strings.HasPrefix(flag.Long, "-") && strings.ContainsAny(flag.Long[1:], "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return fill.ShellQuoteFor("powershell", value)
	}
	return fill.ShellQuote(value)
}

func isPlaceholderValue(value string) bool {
	return strings.Contains(value, "{{") && strings.Contains(value, "}}")
}

func flagNameMatches(option index.Flag, word string) bool {
	word = strings.Trim(word, "-/")
	long := strings.TrimLeft(option.Long, "-/")
	short := strings.TrimPrefix(option.Short, "-")
	if long != "" && strings.EqualFold(word, long) {
		return true
	}
	if strings.HasPrefix(option.Short, "/") {
		short = strings.TrimPrefix(option.Short, "/")
		return short != "" && strings.EqualFold(word, short)
	}
	return short != "" && word == short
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
		if option.Long != "" && optionTokenMatches(token.text, option.Long) {
			return true
		}
		if option.Short == "" {
			continue
		}
		if optionTokenMatches(token.text, option.Short) {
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

func optionTokenMatches(token, option string) bool {
	if token == option {
		return true
	}
	if option == "" {
		return false
	}
	if strings.HasPrefix(option, "/") {
		return strings.EqualFold(token, option) ||
			strings.HasPrefix(strings.ToLower(token), strings.ToLower(option)+"=") ||
			strings.HasPrefix(strings.ToLower(token), strings.ToLower(option)+":")
	}
	return strings.HasPrefix(token, option+"=") || strings.HasPrefix(token, option+":")
}

func optionPicked(picked []selectedFlag, option index.Flag) bool {
	for _, current := range picked {
		if current.flag.Long != "" && current.flag.Long == option.Long {
			return true
		}
		if current.flag.Short != "" && current.flag.Short == option.Short {
			return true
		}
	}
	return false
}

// valueOptionTargets adds targets for value-taking options whose names appear
// in the query. This is deliberately narrower than matching every query word
// against every flag: only options that need a value, expose a typed value, or
// document a closed set of choices are considered.
func valueOptionTargets(query string, doc index.CommandDocs) []optionTarget {
	var targets []optionTarget
	seen := make(map[string]bool)
	for _, flag := range doc.Flags {
		if !flag.TakesValue && len(flag.Values) == 0 && flag.ValueKind == "" && flag.ValueName == "" {
			continue
		}
		name, ok := flagNameInQuery(flag, query)
		if !ok {
			continue
		}
		target := optionTarget{words: []string{name}}
		if _, ok := optionValueFor(flag, query, target); !ok && flag.TakesValue {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		targets = append(targets, target)
	}
	return targets
}

func flagNameInQuery(flag index.Flag, query string) (string, bool) {
	if long := strings.TrimLeft(flag.Long, "-"); long != "" {
		for _, word := range splitWords(query) {
			if strings.EqualFold(word, long) {
				return strings.ToLower(word), true
			}
		}
	}
	if strings.HasPrefix(flag.Long, "/") {
		for _, token := range scanTokens(query) {
			if optionTokenMatches(token.text, flag.Long) {
				return strings.TrimLeft(flag.Long, "/"), true
			}
		}
	}
	short := strings.TrimPrefix(flag.Short, "-")
	if short == "" {
		return "", false
	}
	for _, token := range scanTokens(query) {
		text := strings.Trim(token.text, `"'`)
		switch {
		case optionTokenMatches(text, flag.Short):
			return short, true
		case flag.Attached && len(text) > len(flag.Short) && strings.HasPrefix(text, flag.Short):
			return short, true
		}
	}
	return "", false
}

func optionValueFor(flag index.Flag, query string, target optionTarget) (string, bool) {
	if target.value != "" {
		return cleanQueryValue(target.value), true
	}
	if len(flag.Values) > 0 {
		if value, ok := documentedValueInQuery(flag.Values, query); ok {
			return value, true
		}
	}
	if value, ok := valueAfterFlag(flag, query); ok {
		return value, true
	}
	if value, ok := placeholderForKind(flag.ValueKind); ok {
		return value, true
	}
	if value, ok := placeholderForName(flag.ValueName); ok {
		return value, true
	}
	return "", false
}

func documentedValueInQuery(values []string, query string) (string, bool) {
	for _, token := range scanTokens(query) {
		word := strings.ToLower(strings.Trim(token.text, `"'.,;:()[]{}`))
		for _, value := range values {
			if strings.EqualFold(word, value) {
				return value, true
			}
		}
	}
	return "", false
}

var valueStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "to": true, "into": true,
	"for": true, "with": true, "using": true, "by": true, "from": true,
	"in": true, "on": true, "at": true, "as": true, "and": true, "or": true,
	"than": true, "then": true, "that": true, "this": true,
}

func valueAfterFlag(flag index.Flag, query string) (string, bool) {
	tokens := scanTokens(query)
	longName := strings.TrimLeft(flag.Long, "-")
	shortName := strings.TrimPrefix(flag.Short, "-")
	for i, token := range tokens {
		text := strings.Trim(token.text, `"'`)
		longEq := longName + "="
		switch {
		case longName != "" && strings.HasPrefix(text, longEq):
			return cleanQueryValue(strings.TrimPrefix(text, longEq)), true
		case longName != "" && strings.HasPrefix(flag.Long, "-") &&
			strings.HasPrefix(strings.ToLower(text), strings.ToLower(flag.Long)+"="):
			return cleanQueryValue(text[len(flag.Long)+1:]), true
		case longName != "" && strings.EqualFold(text, longName):
			return valueAtToken(flag, query, tokens, i+1)
		case longName != "" && strings.EqualFold(strings.TrimLeft(text, "-/"), longName):
			return valueAtToken(flag, query, tokens, i+1)
		case strings.HasPrefix(flag.Long, "/") && strings.EqualFold(text, flag.Long):
			return valueAtToken(flag, query, tokens, i+1)
		case strings.HasPrefix(flag.Long, "/") && strings.HasPrefix(strings.ToLower(text), strings.ToLower(flag.Long)+":"):
			return cleanQueryValue(text[len(flag.Long)+1:]), true
		case shortName != "" && (text == shortName || text == flag.Short):
			return valueAtToken(flag, query, tokens, i+1)
		case shortName != "" && strings.HasPrefix(text, shortName+"="):
			return cleanQueryValue(strings.TrimPrefix(text, shortName+"=")), true
		case flag.Attached && shortName != "" && strings.HasPrefix(text, shortName) && len(text) > len(shortName):
			return cleanQueryValue(text[len(shortName):]), true
		}
	}
	return "", false
}

func valueAtToken(flag index.Flag, query string, tokens []shellToken, index int) (string, bool) {
	for index < len(tokens) {
		text := tokens[index].text
		clean := strings.ToLower(strings.Trim(text, `"'.,;:()[]{}`))
		if clean == "" || valueStopWords[clean] {
			index++
			continue
		}
		if isQuotedToken(text) {
			return cleanQueryValue(text), true
		}
		if valueNameIsDate(flag.ValueName) {
			if value, ok := dateValueInQuery(query); ok {
				return value, true
			}
		}
		if valueTokenLooksConcrete(flag, text) {
			return cleanQueryValue(text), true
		}
		return "", false
	}
	return "", false
}

func isQuotedToken(text string) bool {
	if len(text) < 2 {
		return false
	}
	return (text[0] == '\'' && text[len(text)-1] == '\'') ||
		(text[0] == '"' && text[len(text)-1] == '"')
}

func cleanQueryValue(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"'`)
	value = strings.TrimRight(value, `.,;:)]}`)
	return strings.TrimSpace(value)
}

func valueNameIsDate(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(name, "date") || strings.Contains(name, "time")
}

var dateValueRE = regexp.MustCompile(`(?i)\b(?:yesterday|today|tomorrow|now|last\s+(?:week|month|year|monday|tuesday|wednesday|thursday|friday|saturday|sunday)|\d{4}-\d{2}-\d{2}|\d+\s+(?:second|minute|hour|day|week|month|year)s?\s+ago)\b`)

func dateValueInQuery(query string) (string, bool) {
	match := dateValueRE.FindString(query)
	if match == "" {
		return "", false
	}
	return match, true
}

var numberValueRE = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
var fileExtensionRE = regexp.MustCompile(`\.[A-Za-z0-9]{1,5}$`)

func valueTokenLooksConcrete(flag index.Flag, token string) bool {
	token = cleanQueryValue(token)
	if token == "" {
		return false
	}
	lower := strings.ToLower(token)
	kind := strings.ToLower(flag.ValueKind)
	name := strings.ToLower(flag.ValueName)
	switch {
	case kind == docs.ValueKindURL || strings.Contains(name, "url") || strings.Contains(name, "uri"):
		return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
	case kind == docs.ValueKindFile || kind == docs.ValueKindPath || kind == docs.ValueKindDirectory ||
		strings.Contains(name, "file") || strings.Contains(name, "path") || strings.Contains(name, "dir"):
		return looksLikePath(token)
	case kind == docs.ValueKindPattern || strings.Contains(name, "pattern") || strings.Contains(name, "regex"):
		return strings.ContainsAny(token, "*?[]")
	case kind == docs.ValueKindUser || kind == docs.ValueKindHost || kind == docs.ValueKindCommand:
		return false
	case strings.Contains(name, "num") || name == "int" || strings.Contains(name, "count"):
		return numberValueRE.MatchString(token)
	default:
		return false
	}
}

func looksLikePath(value string) bool {
	return strings.ContainsAny(value, `/\`) ||
		strings.HasPrefix(value, "~") ||
		strings.HasPrefix(value, ".") ||
		fileExtensionRE.MatchString(value)
}

func placeholderForKind(kind string) (string, bool) {
	switch strings.ToLower(kind) {
	case docs.ValueKindFile, docs.ValueKindPath:
		return "{{path}}", true
	case docs.ValueKindDirectory:
		return "{{path}}", true
	case docs.ValueKindUser:
		return "{{user}}", true
	case docs.ValueKindGroup:
		return "{{group}}", true
	case docs.ValueKindHost:
		return "{{host}}", true
	case docs.ValueKindCommand:
		return "{{command}}", true
	case docs.ValueKindURL:
		return "{{url}}", true
	case docs.ValueKindPattern:
		return "{{pattern}}", true
	}
	return "", false
}

func placeholderForName(name string) (string, bool) {
	return placeholderForKind(docs.ValueKindFromName(name))
}

func optionTargets(query string) []optionTarget {
	words := splitWords(query)
	lower := strings.ToLower(query)
	var targets []optionTarget
	seen := make(map[string]bool)

	addOne := func(word string, descriptions bool, value string) {
		word = normalizeTargetWord(word)
		if word == "" || seen[word] {
			return
		}
		seen[word] = true
		targets = append(targets, optionTarget{words: []string{word}, descriptions: descriptions, value: value})
	}
	add := func(words []string, descriptions bool) {
		for _, word := range words {
			addOne(word, descriptions, "")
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
		addOne(match[1], false, cleanQueryValue(match[2]))
	}
	for _, match := range explicitPowerShellFlagRE.FindAllStringSubmatch(query, -1) {
		addOne(match[1], false, cleanQueryValue(match[2]))
	}
	for _, match := range explicitCmdFlagRE.FindAllStringSubmatch(query, -1) {
		addOne(match[1], false, cleanQueryValue(match[2]))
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

var explicitFlagRE = regexp.MustCompile(`(?:^|\s)(--[A-Za-z0-9][A-Za-z0-9-]*|-[A-Za-z0-9])(?:=("[^"]*"|'[^']*'|\S+))?`)
var explicitPowerShellFlagRE = regexp.MustCompile(`(?:^|\s)(-[A-Za-z][A-Za-z0-9-]+)(?:[=:]("[^"]*"|'[^']*'|\S+))?`)
var explicitCmdFlagRE = regexp.MustCompile(`(?:^|\s)(/[A-Za-z?][A-Za-z0-9?_-]*)(?::("[^"]*"|'[^']*'|\S+))?`)

func normalizeTargetWord(word string) string {
	word = strings.Trim(word, "-/")
	if word == "" {
		return ""
	}
	if len(word) == 1 {
		// Single-letter short flags are case-sensitive.
		return word
	}
	return strings.ToLower(word)
}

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

// descriptionKeywords reduces a man page option description to a small set of
// words that can participate in the conservative keyword fallback. It is a
// proof of concept: descriptions with a negation are skipped entirely. The
// fallback needs either two distinct keyword matches or one rare, longer word
// that appears in only one documented option, and it never adds a required
// value option.
func descriptionKeywords(description string) []string {
	if description == "" || descriptionHasNegation(description) {
		return nil
	}
	seen := make(map[string]bool)
	var keywords []string
	for _, word := range splitWords(description) {
		if len(word) < 4 || keywordStopWords[word] || seen[word] {
			continue
		}
		seen[word] = true
		keywords = append(keywords, word)
		if len(keywords) == 8 {
			break
		}
	}
	return keywords
}

var descriptionNegationWords = map[string]bool{
	"not": true, "no": true, "never": true, "without": true, "non": true,
	"exclude": true, "excludes": true, "excluding": true,
	"ignore": true, "ignores": true, "ignoring": true, "ignored": true,
	"skip": true, "skips": true, "skipping": true,
	"omit": true, "omits": true, "omitting": true,
	"disable": true, "disables": true, "disabled": true,
	"unless": true, "except": true,
}

func descriptionHasNegation(description string) bool {
	lower := strings.ToLower(description)
	for _, phrase := range []string{"don't", "doesn't", "isn't", "aren't", "won't", "can't", "cannot"} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	for _, word := range splitWords(description) {
		if descriptionNegationWords[word] {
			return true
		}
	}
	return false
}

const (
	// keywordWeight scales inverse-document-frequency scores so ties are exact
	// without floating-point comparisons.
	keywordWeight = 1000
	// distinctiveKeywordMinLen is the shortest query word allowed to select a
	// flag on its own. Short words such as "size" are too ambiguous.
	distinctiveKeywordMinLen = 6
	// singleKeywordMinOptions keeps a one-word match from looking distinctive
	// in a command that documents only a couple of options.
	singleKeywordMinOptions = 3
	// keywordScoreMargin is the lead the winner must have over the runner-up.
	keywordScoreMargin = keywordWeight / 4
)

func applyKeywordOptions(command string, insertAt int, query string, doc index.CommandDocs) (string, bool) {
	if len(doc.Flags) == 0 || insertAt < 0 || insertAt > len(command) {
		return "", false
	}
	if queryHasNegation(query) {
		// A weak description match must not turn "without delete" into
		// -delete. Strong option cues still work independently.
		return "", false
	}

	var keywordFlags []index.Flag
	for _, flag := range doc.Flags {
		if !flag.TakesValue && len(flag.Keywords) > 0 {
			keywordFlags = append(keywordFlags, flag)
		}
	}
	if len(keywordFlags) == 0 {
		return "", false
	}

	type wordInfo struct {
		word        string
		df          int
		distinctive bool
	}
	var words []wordInfo
	for _, word := range splitWords(query) {
		if len(word) < 4 || keywordStopWords[word] {
			continue
		}
		df := 0
		for _, flag := range keywordFlags {
			if flagKeywordMatches(flag, word) {
				df++
			}
		}
		if df == 0 {
			continue
		}
		words = append(words, wordInfo{
			word:        word,
			df:          df,
			distinctive: len(word) >= distinctiveKeywordMinLen && df == 1,
		})
	}
	if len(words) == 0 {
		return "", false
	}

	type candidate struct {
		flag  index.Flag
		score int
	}
	var best []candidate
	bestScore, secondScore := 0, 0
	for _, flag := range keywordFlags {
		if flagPresent(command, flag) {
			continue
		}
		score := 0
		matches := 0
		strong := 0
		for _, info := range words {
			if !flagKeywordMatches(flag, info.word) {
				continue
			}
			matches++
			score += keywordWeight / info.df
			if info.distinctive {
				strong++
			}
		}
		if matches == 0 {
			continue
		}
		if matches < 2 {
			if strong == 0 || len(keywordFlags) < singleKeywordMinOptions {
				continue
			}
		}
		switch {
		case score > bestScore:
			secondScore = bestScore
			bestScore = score
			best = []candidate{{flag: flag, score: score}}
		case score == bestScore:
			best = append(best, candidate{flag: flag, score: score})
		case score > secondScore:
			secondScore = score
		}
	}
	if len(best) != 1 {
		// An ambiguous keyword match is not safe enough to compose.
		return "", false
	}
	if secondScore > 0 && bestScore-secondScore < keywordScoreMargin {
		// A narrow lead is still ambiguous.
		return "", false
	}
	return insertSelected(command, insertAt, []selectedFlag{{flag: best[0].flag}})
}

func flagKeywordMatches(flag index.Flag, word string) bool {
	for _, keyword := range flag.Keywords {
		if keywordMatches(keyword, word) {
			return true
		}
	}
	return false
}

func keywordMatches(keyword, word string) bool {
	keyword = strings.ToLower(keyword)
	word = strings.ToLower(word)
	if keyword == word {
		return true
	}
	if len(word) >= 4 && strings.HasPrefix(keyword, word) &&
		isInflection(strings.TrimPrefix(keyword, word)) {
		return true
	}
	if len(keyword) >= 4 && strings.HasPrefix(word, keyword) &&
		isInflection(strings.TrimPrefix(word, keyword)) {
		return true
	}
	return false
}

var queryNegationWords = map[string]bool{
	"without": true, "not": true, "never": true, "no": true,
	"exclude": true, "excludes": true, "excluding": true,
	"except": true, "unless": true, "non": true, "cannot": true,
}

func queryHasNegation(query string) bool {
	for _, word := range splitWords(query) {
		if queryNegationWords[word] {
			return true
		}
	}
	return false
}

var keywordStopWords = map[string]bool{
	"with": true, "without": true, "including": true, "using": true, "and": true,
	"the": true, "a": true, "an": true, "of": true, "to": true, "in": true,
	"on": true, "at": true, "by": true, "as": true, "or": true, "if": true,
	"file": true, "files": true, "directory": true, "directories": true,
	"path": true, "paths": true, "command": true, "commands": true,
	"option": true, "options": true, "show": true, "shows": true,
	"list": true, "lists": true, "display": true, "displays": true,
	"print": true, "prints": true, "output": true, "outputs": true,
	"value": true, "values": true, "all": true, "any": true, "each": true,
	"every": true, "some": true, "this": true, "that": true, "these": true,
	"those": true, "from": true, "into": true, "onto": true, "over": true,
	"under": true, "when": true, "where": true, "which": true, "while": true,
	"also": true, "only": true, "just": true, "like": true, "such": true,
	"more": true, "most": true, "less": true, "least": true, "very": true,
	"same": true, "other": true, "another": true, "instead": true,
	"rather": true, "than": true, "then": true, "there": true, "their": true,
	"them": true, "they": true, "your": true, "yours": true, "our": true,
	"ours": true, "you": true, "use": true, "used": true, "uses": true,
	"make": true, "makes": true, "made": true, "can": true, "may": true,
	"will": true, "should": true, "must": true, "does": true, "doesn't": true,
	"don't": true, "not": true, "never": true, "no": true,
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
