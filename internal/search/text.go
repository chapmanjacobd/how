package search

import (
	"math"
	"strconv"
	"strings"
)

// commandWords returns the lowercased first word and the two-word command
// prefix without allocating a slice for every reference entry. A leading
// uppercase environment assignment with a simple value, such as
// GIT_LFS_SKIP_SMUDGE=1, is skipped so the program that runs remains the
// command's first word.
func commandWords(command string) (first, prefix string) {
	i := 0
	for {
		for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
			i++
		}
		start := i
		for i < len(command) && command[i] != ' ' && command[i] != '\t' {
			i++
		}
		if start == i {
			return "", ""
		}
		if isEnvAssignment(command[start:i]) {
			continue
		}
		first = strings.ToLower(command[start:i])
		break
	}
	for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
		i++
	}
	secondStart := i
	for i < len(command) && command[i] != ' ' && command[i] != '\t' {
		i++
	}
	if secondStart < i && isCommandWord(command[secondStart:i]) {
		prefix = first + " " + strings.ToLower(command[secondStart:i])
	}
	return first, prefix
}

// isEnvAssignment reports whether word is an uppercase NAME=value token with
// an unquoted alphanumeric value that sets an environment variable before a
// command. Quoted, interpolated, and placeholder values are left alone because
// they may contain a shell statement rather than a single command.
func isEnvAssignment(word string) bool {
	name, value, ok := strings.Cut(word, "=")
	if !ok || name == "" || value == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '_' || c >= 'A' && c <= 'Z' {
			continue
		}
		if i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

func textMentionsAny(text string, words []string) bool {
	for _, word := range words {
		if textContainsWord(text, word) {
			return true
		}
	}
	return false
}

func meaningfulQueryWords(text string) []string {
	words := make([]string, 0)
	seen := make(map[string]bool)
	for _, word := range wordList(text) {
		if stopWords[word] || len(word) < 3 {
			continue
		}
		key := stem(word)
		if seen[key] {
			continue
		}
		seen[key] = true
		words = append(words, word)
	}
	return words
}

func queryCoverage(view *entryView, words []string) int {
	coverage := 0
	for _, word := range words {
		if queryWordMatches(view.all, word) {
			coverage++
		}
	}
	return coverage
}

func queryWordMatches(text, word string) bool {
	if textContainsQueryWord(text, word) {
		return true
	}
	for _, synonym := range synonyms[word] {
		if textContainsQueryWord(text, synonym) {
			return true
		}
	}
	return false
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}

func firstCommandWord(command string) string {
	first, _ := commandWords(command)
	return first
}

func isCommandWord(word string) bool {
	if word == "" || strings.HasPrefix(word, "-") || strings.HasPrefix(word, "{{") {
		return false
	}
	for _, r := range word {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// eachWord calls fn for each ASCII alphanumeric word in text. fn returns true
// to stop the scan. The callback receives a substring of text, so scans of
// pre-lowercased fields do not allocate.
func eachWord(text string, fn func(string) bool) bool {
	start := -1
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			if fn(text[start:i]) {
				return true
			}
			start = -1
		}
	}
	if start >= 0 {
		return fn(text[start:])
	}
	return false
}

var negationWords = map[string]bool{
	"without": true, "not": true, "never": true,
	"disable": true, "disabled": true, "skip": true,
	"exclude": true, "excluding": true,
}

func hasNegation(text string) bool {
	found := false
	eachWord(text, func(word string) bool {
		if negationWords[word] {
			found = true
			return true
		}
		return false
	})
	return found
}

// negatesQuery reports whether the description uses a negation word directly
// on a term from the query, as in "copy without preserving permissions" for
// the request "copy files preserving permissions".
func negatesQuery(description string, queryWords map[string]bool) bool {
	remaining := 0
	found := false
	eachWord(description, func(word string) bool {
		if remaining > 0 {
			if queryWords[word] {
				found = true
				return true
			}
			remaining--
		}
		if negationWords[word] {
			remaining = 6
		}
		return false
	})
	return found
}

func wordList(text string) []string {
	var words []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			words = append(words, strings.ToLower(b.String()))
			b.Reset()
		}
	}
	for _, r := range text {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return words
}

func modifierWords(query string) []string {
	words := wordList(query)
	collecting := false
	seen := make(map[string]bool)
	var out []string
	for _, word := range words {
		switch word {
		case "with", "including", "using", "last", "than":
			collecting = true
			continue
		case "and":
			continue
		}
		if !collecting || stopWords[word] || len(word) < 3 {
			continue
		}
		if _, err := strconv.Atoi(word); err == nil {
			continue
		}
		if seen[word] {
			continue
		}
		seen[word] = true
		out = append(out, word)
	}
	return out
}

// coversQueryWords reports whether an entry mentions every meaningful word in
// the request. Short words and stop words are ignored so "a", "the", and "in"
// do not prevent an otherwise complete match.
func coversQueryWords(view *entryView, queryWords map[string]bool) bool {
	meaningful := 0
	for word := range queryWords {
		if len(word) < 4 || stopWords[word] {
			continue
		}

		meaningful++
		if !textContainsWord(view.all, word) {
			return false
		}
	}
	return meaningful >= 2
}

func descriptionPhraseCoverage(description, query string) int {
	descriptionWords := filteredWords(description)
	queryWords := filteredWords(query)
	longest := 0
	for start := range queryWords {
		for position := range descriptionWords {
			length := 0
			for q, d := start, position; q < len(queryWords) && d < len(descriptionWords); q, d = q+1, d+1 {
				if !sameSearchWord(queryWords[q], descriptionWords[d]) {
					break
				}
				length++
			}
			if length > longest {
				longest = length
			}
		}
	}
	return longest
}

func filteredWords(text string) []string {
	words := wordList(text)
	filtered := words[:0]
	for _, word := range words {
		if stopWords[word] || len(word) < 3 {
			continue
		}
		filtered = append(filtered, word)
	}
	return filtered
}

func sameSearchWord(want, got string) bool {
	return want == got || len(want) >= 4 && strings.HasPrefix(got, want) ||
		len(got) >= 4 && strings.HasPrefix(want, got)
}

func textContainsWord(text, word string) bool {
	if word == "" {
		return false
	}
	return eachWord(text, func(candidate string) bool {
		if candidate == word {
			return true
		}
		if len(word) < 4 || len(candidate) < 4 {
			return false
		}
		return strings.HasPrefix(candidate, word) || strings.HasPrefix(word, candidate)
	})
}

func descriptionContainsPhrase(description, query string) bool {
	queryPhrase := strings.Join(wordList(query), " ")
	if queryPhrase == "" {
		return false
	}
	descriptionPhrase := strings.Join(wordList(description), " ")
	return descriptionPhrase == queryPhrase
}

func textContainsQueryWord(text, word string) bool {
	if textContainsWord(text, word) {
		return true
	}
	want := stem(word)
	return eachWord(text, func(candidate string) bool {
		return stem(candidate) == want
	})
}

func containsValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func sameWord(word, want string) bool {
	word = strings.Trim(strings.ToLower(word), `"'.,;:()[]{}`)
	return word == want
}
