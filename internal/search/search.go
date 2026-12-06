// Package search ranks the compiled command reference table for a natural
// language request. Ranking fuses BM25 lexical matching with Model2Vec
// embeddings, then applies small boosts for recipes and command names.
package search

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/model"
)

// Source is one searchable reference table.
type Source struct {
	Name   string
	Index  *index.Index
	Recipe bool
}

// Result is one ranked command.
type Result struct {
	Entry     index.Entry
	Score     float64
	Semantic  float64
	Lexical   float64
	Recipe    bool
	Generated bool
}

type sourceState struct {
	source *Source
	bm25   *bm25
}

// Searcher ranks entries from one or more sources.
type Searcher struct {
	sources  []sourceState
	model    *model.Model
	platform string
	titles   map[string]bool
}

// New prepares a searcher. A nil model disables semantic ranking.
func New(sources []Source, m *model.Model, platform string) *Searcher {
	s := &Searcher{
		model:    m,
		platform: platform,
		titles:   make(map[string]bool),
	}
	for i := range sources {
		src := &sources[i]
		if src.Index == nil || src.Index.Count() == 0 {
			continue
		}
		s.sources = append(s.sources, sourceState{
			source: src,
			bm25:   newBM25(src.Index.Entries),
		})
		for _, entry := range src.Index.Entries {
			title := strings.ToLower(strings.TrimSpace(entry.Title))
			if title != "" {
				s.titles[title] = true
			}
		}
	}
	return s
}

// Search returns up to limit commands, best first.
func (s *Searcher) Search(query string, limit int) []Result {
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 {
		return nil
	}
	intent := intentText(query)
	terms := queryTerms(intent)
	queryTokens := make(map[string]bool)
	for _, term := range tokenize(intent) {
		queryTokens[term] = true
	}
	wantsRecursive := hasDirectoryLikeToken(query)
	wantsRenameExtension := renameExtensionRE.MatchString(query)
	wantsDestination := queryWantsDestination(query)
	queryLower := strings.ToLower(query)
	queryWords := rawWords(query)
	wantsContainerList := queryTokens[stem("container")] && !strings.Contains(queryLower, "container image")
	queryNegative := hasNegation(queryLower)
	modifiers := modifierWords(query)

	type candidate struct {
		source   *sourceState
		entryIx  int
		lexical  float64
		semantic float64
	}
	var candidates []candidate

	useSemantic := s.model != nil
	var queryVec []float32
	if useSemantic {
		semanticText := semanticQuery(semanticInput(query))
		if wantsDestination {
			semanticText += " save to a specific file"
		}
		queryVec = s.model.Embed(semanticText)
	}

	for i := range s.sources {
		src := &s.sources[i]
		idx := src.source.Index
		for j, entry := range idx.Entries {
			if !s.platformOK(entry.Platform) {
				continue
			}
			c := candidate{
				source:  src,
				entryIx: j,
				lexical: src.bm25.score(terms, j),
			}
			if useSemantic && idx.Dim > 0 && len(queryVec) == idx.Dim {
				c.semantic = idx.Similarity(queryVec, j)
			}
			candidates = append(candidates, c)
		}
	}
	if len(candidates) == 0 {
		return nil
	}

	// Calibrate scores so a weak best match does not look as confident as a
	// strong one. BM25 growth is unbounded; cosine similarity is roughly
	// bounded but model-specific.
	results := make([]Result, 0, len(candidates))
	for _, c := range candidates {
		entry := c.source.source.Index.Entries[c.entryIx]
		lexNorm := clamp(c.lexical/18, 0, 1)
		semNorm := 0.0
		if useSemantic && c.source.source.Index.Dim > 0 {
			semNorm = clamp((c.semantic-0.30)/0.50, 0, 1)
		}

		description := strings.ToLower(entry.Description)
		if !queryNegative && negatesQuery(description, queryWords) {
			lexNorm *= 0.25
			semNorm *= 0.5
		}

		score := lexNorm
		if useSemantic && c.source.source.Index.Dim > 0 {
			score = 0.55*semNorm + 0.45*lexNorm
		}
		if c.source.source.Recipe {
			score += 0.18
		} else if s.hasTitleBoost(entry, queryTokens) {
			score += 0.08
		}
		if commonCommands[firstCommandWord(entry.Command)] {
			score += 0.03
		}

		if wantsRecursive && (strings.Contains(description, "recursive") ||
			strings.Contains(description, "all files") ||
			strings.Contains(description, "all matching")) {
			score += 0.12
		}
		if wantsRenameExtension && (strings.Contains(description, "extension") ||
			strings.Contains(entry.Command, "old_ext")) {
			score += 0.25
		}
		if c.source.source.Recipe && wantsDestination &&
			(strings.Contains(entry.Command, "{{destination}}") || strings.Contains(entry.Command, " -o ")) {
			score += 0.12
		}
		if wantsContainerList && (strings.Contains(entry.Command, "docker ps") ||
			strings.Contains(entry.Command, "docker container ls") ||
			strings.Contains(entry.Command, "podman ps")) {
			score += 0.10
		}
		if prefix := commandPrefix(entry.Command); prefix != "" && strings.Contains(prefix, " ") {
			if queryStartsWithCommand(queryLower, prefix) {
				score += 0.30
			}
		}
		if len(modifiers) > 0 {
			text := strings.ToLower(entry.Title + " " + entry.Description + " " + entry.Command)
			hits := 0
			for _, modifier := range modifiers {
				if textContainsWord(text, modifier) {
					hits++
				}
			}
			if hits > 0 {
				score += math.Min(0.12, 0.06*float64(hits))
			}
		}
		results = append(results, Result{
			Entry:    entry,
			Score:    score,
			Semantic: semNorm,
			Lexical:  lexNorm,
			Recipe:   c.source.source.Recipe,
		})
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Lexical > results[j].Lexical
	})

	return dedupe(results, limit)
}

func (s *Searcher) platformOK(platform string) bool {
	switch platform {
	case "", "common":
		return s.platform == "" || s.platform == "common" || platform == "common"
	}
	if s.platform == "" || s.platform == "common" {
		return false
	}
	return platform == s.platform || platform == "common"
}

func (s *Searcher) hasTitleBoost(entry index.Entry, queryTokens map[string]bool) bool {
	title := strings.ToLower(strings.TrimSpace(entry.Title))
	if title == "" {
		return false
	}
	parts := tokenize(title)
	if len(parts) == 0 || !commonCommands[parts[0]] {
		return false
	}
	for _, part := range parts {
		if !queryTokens[part] {
			return false
		}
	}
	return true
}

// commonCommands limits the title boost to commands a user is likely to name.
// Without it, obscure pages such as "ports" or "mpicc" win queries that
// merely contain an English word matching their title.
var commonCommands = map[string]bool{
	"7z": true, "apt": true, "awk": true, "base64": true, "cargo": true,
	"cat": true, "cd": true, "chmod": true, "chown": true, "cp": true,
	"curl": true, "cut": true, "date": true, "df": true, "dig": true,
	"diff": true, "docker": true, "du": true, "ffmpeg": true, "ffprobe": true,
	"find": true, "free": true, "git": true, "go": true, "gofmt": true,
	"gpg": true, "grep": true, "gunzip": true, "gzip": true, "head": true,
	"ip":         true,
	"journalctl": true, "jq": true, "kill": true, "killall": true, "ln": true,
	"lsof": true, "ls": true, "magick": true, "make": true, "mkdir": true,
	"mount": true, "mpv": true, "mv": true, "nc": true, "nmap": true,
	"npm": true, "pwgen": true, "qrencode": true, "sleep": true, "source": true,
	"openssl": true, "passwd": true, "pgrep": true, "ping": true, "pip": true,
	"pkill": true, "ps": true, "python": true, "readlink": true, "rm": true,
	"rmdir": true, "rsync": true, "scp": true, "sed": true, "sha256sum": true,
	"sort": true, "ss": true, "ssh": true, "stat": true, "systemctl": true,
	"tail": true, "tar": true, "tcpdump": true, "top": true, "touch": true,
	"traceroute": true, "umount": true, "uniq": true, "unzip": true,
	"uptime": true, "useradd": true, "uuidgen": true, "wc": true, "zip": true,
}

func dedupe(results []Result, limit int) []Result {
	out := make([]Result, 0, limit)
	seen := make(map[string]bool, limit)
	for _, result := range results {
		key := result.Entry.Command
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, result)
		if len(out) == limit {
			break
		}
	}
	return out
}

// queryTerms returns weighted, stemmed query terms, including a small
// synonym expansion for common shell vocabulary.
func queryTerms(query string) map[string]float64 {
	terms := make(map[string]float64)
	for _, term := range tokenize(query) {
		terms[term] = 1
		for _, synonym := range synonymTerms[term] {
			s := stem(synonym)
			if _, ok := terms[s]; !ok {
				terms[s] = 0.5
			}
		}
	}
	return terms
}

var synonymTerms = func() map[string][]string {
	terms := make(map[string][]string, len(synonyms))
	for word, list := range synonyms {
		terms[stem(word)] = append(terms[stem(word)], list...)
	}
	return terms
}()

var synonyms = map[string][]string{
	"folder":     {"directory"},
	"folders":    {"directory"},
	"dir":        {"directory"},
	"movie":      {"video"},
	"movies":     {"video"},
	"film":       {"video"},
	"picture":    {"image"},
	"photo":      {"image"},
	"pictures":   {"image"},
	"delete":     {"remove"},
	"remove":     {"delete"},
	"copy":       {"cp"},
	"move":       {"mv"},
	"show":       {"list", "display"},
	"display":    {"show", "list"},
	"search":     {"find", "grep"},
	"find":       {"search"},
	"download":   {"fetch"},
	"fetch":      {"download"},
	"compress":   {"archive", "gzip", "zip"},
	"archive":    {"compress", "tar"},
	"extract":    {"unzip", "untar"},
	"unzip":      {"extract"},
	"usage":      {"size"},
	"size":       {"usage"},
	"hostname":   {"name", "names"},
	"hostnames":  {"name", "names"},
	"container":  {"docker"},
	"containers": {"docker"},
	"open":       {"listening"},
	"listening":  {"open"},
	"modified":   {"recent"},
	"recent":     {"modified"},
	"big":        {"large"},
	"bigger":     {"larger"},
	"greater":    {"larger"},
	"log":        {"logs"},
	"logs":       {"log"},
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}

func firstCommandWord(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

func commandPrefix(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	prefix := strings.ToLower(fields[0])
	if len(fields) > 1 && isCommandWord(fields[1]) {
		prefix += " " + strings.ToLower(fields[1])
	}
	return prefix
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

func rawWords(text string) map[string]bool {
	words := make(map[string]bool)
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			words[strings.ToLower(b.String())] = true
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

var negationWords = map[string]bool{
	"without": true, "not": true, "never": true,
	"disable": true, "disabled": true, "skip": true,
	"exclude": true, "excluding": true,
}

func hasNegation(text string) bool {
	words := rawWords(text)
	for word := range negationWords {
		if words[word] {
			return true
		}
	}
	return false
}

// negatesQuery reports whether the description uses a negation word directly
// on a term from the query, as in "copy without preserving permissions" for
// the request "copy files preserving permissions".
func negatesQuery(description string, queryWords map[string]bool) bool {
	words := wordList(description)
	for i, word := range words {
		if !negationWords[word] {
			continue
		}
		for j := i + 1; j < len(words) && j <= i+6; j++ {
			if queryWords[words[j]] {
				return true
			}
		}
	}
	return false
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

func textContainsWord(text, word string) bool {
	for candidate := range rawWords(text) {
		if candidate == word {
			return true
		}
		if len(word) >= 4 && (strings.HasPrefix(candidate, word) || strings.HasPrefix(word, candidate)) {
			return true
		}
	}
	return false
}

func queryStartsWithCommand(queryLower, prefix string) bool {
	if strings.HasPrefix(queryLower, prefix) {
		return true
	}
	for _, verb := range []string{"list ", "show ", "display ", "print "} {
		if strings.HasPrefix(queryLower, verb+prefix) {
			return true
		}
	}
	return false
}

var (
	portNumberRE = regexp.MustCompile(`(?i)\bport\s+\d{1,5}\b`)
	colonPortRE  = regexp.MustCompile(`:\d{1,5}\b`)

	urlTokenRE        = regexp.MustCompile(`(?i)https?://\S+`)
	quotedTokenRE     = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	numberTokenRE     = regexp.MustCompile(`^\d+(?:\.\d+)?(?:[a-z]{1,3})?$`)
	fileExtRE         = regexp.MustCompile(`\.[A-Za-z0-9]{1,5}$`)
	renameExtensionRE = regexp.MustCompile(`(?i)\brename\s+(?:all\s+)?(?:\*?\.?)([a-z0-9]+)\s+files?\s+(?:to|as)\s+(?:\*?\.?)([a-z0-9]+)\b`)
)

func queryWantsDestination(query string) bool {
	lower := " " + strings.ToLower(query) + " "
	if !strings.Contains(lower, " to ") && !strings.Contains(lower, " into ") &&
		!strings.Contains(lower, " as ") && !strings.Contains(lower, " save ") {
		return false
	}
	for _, field := range strings.Fields(query) {
		token := strings.Trim(field, `"'()[]{}.,;:`)
		if strings.HasPrefix(token, "http://") || strings.HasPrefix(token, "https://") {
			continue
		}
		if strings.Contains(token, "/") || fileExtRE.MatchString(token) {
			return true
		}
	}
	return false
}

// semanticInput keeps values that help semantic matching, such as the old and
// new extensions in a rename request, while removing URLs, paths, quoted
// strings, numbers and the values in replace/search phrases.
func semanticInput(query string) string {
	q := urlTokenRE.ReplaceAllString(query, " ")
	q = quotedTokenRE.ReplaceAllString(q, " ")
	q = stripVerbPhrase(q, "replace", "with")
	q = stripSearchPhrase(q)

	fields := strings.Fields(q)
	out := fields[:0]
	for _, field := range fields {
		token := strings.Trim(field, `"'()[]{}.,;:`)
		if token == "" ||
			strings.ContainsAny(token, `/\`) ||
			strings.HasPrefix(token, ".") ||
			strings.HasPrefix(token, "~") ||
			fileExtRE.MatchString(token) ||
			numberTokenRE.MatchString(token) {
			continue
		}
		out = append(out, field)
	}
	return strings.Join(out, " ")
}

func hasDirectoryLikeToken(query string) bool {
	for _, field := range strings.Fields(query) {
		token := strings.Trim(field, `"'()[]{}.,;:`)
		if strings.HasPrefix(token, "http://") || strings.HasPrefix(token, "https://") {
			continue
		}
		if token == "." || token == ".." || strings.HasPrefix(token, "./") || strings.HasPrefix(token, "~/") {
			return true
		}
		if strings.Contains(token, "/") {
			return true
		}
	}
	return false
}

// intentText strips values that are unlikely to describe the task itself,
// such as paths, URLs, quoted strings, concrete ports, and the old/new values
// in "replace X with Y". The values still reach placeholder filling; they just
// do not dominate lexical ranking.
func intentText(query string) string {
	q := urlTokenRE.ReplaceAllString(query, " ")
	q = quotedTokenRE.ReplaceAllString(q, " ")
	q = stripVerbPhrase(q, "replace", "with")
	q = stripVerbPhrase(q, "rename", "to")
	q = stripSearchPhrase(q)

	fields := strings.Fields(q)
	out := fields[:0]
	for _, field := range fields {
		token := strings.Trim(field, `"'()[]{}.,;:`)
		if token == "" ||
			strings.ContainsAny(token, `/\`) ||
			strings.HasPrefix(token, ".") ||
			strings.HasPrefix(token, "~") ||
			fileExtRE.MatchString(token) ||
			numberTokenRE.MatchString(token) {
			continue
		}
		out = append(out, field)
	}
	return strings.Join(out, " ")
}

// stripVerbPhrase collapses "replace X with Y [in Z]" to "replace" and
// "rename X to Y [in Z]" to "rename", so the values do not dominate ranking.
func stripVerbPhrase(query, verb, connector string) string {
	words := strings.Fields(query)
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); {
		if sameWord(words[i], verb) {
			join := -1
			for j := i + 1; j < len(words); j++ {
				if sameWord(words[j], connector) {
					join = j
					break
				}
			}
			if join >= 0 {
				end := join + 1
				for end < len(words) && !sameWord(words[end], "in") {
					end++
				}
				out = append(out, words[i])
				i = end
				continue
			}
		}
		out = append(out, words[i])
		i++
	}
	return strings.Join(out, " ")
}

// stripSearchPhrase collapses "search for X in Y" to "search in Y" and
// "grep for X" to "grep". The searched value is not an intent keyword.
func stripSearchPhrase(query string) string {
	words := strings.Fields(query)
	for i := 0; i+1 < len(words); i++ {
		if !sameWord(words[i], "search") && !sameWord(words[i], "grep") && !sameWord(words[i], "look") {
			continue
		}
		if !sameWord(words[i+1], "for") {
			continue
		}
		end := i + 2
		for end < len(words) && !sameWord(words[end], "in") {
			end++
		}
		merged := append([]string{}, words[:i+1]...)
		merged = append(merged, words[end:]...)
		return strings.Join(merged, " ")
	}
	return query
}

func sameWord(word, want string) bool {
	word = strings.Trim(strings.ToLower(word), `"'.,;:()[]{}`)
	return word == want
}

// semanticQuery removes concrete port numbers. A specific port such as 8080
// otherwise pulls semantic search toward examples that happen to mention that
// number, while the useful match is the general "which process uses a port"
// entry.
func semanticQuery(query string) string {
	query = portNumberRE.ReplaceAllString(query, "port")
	query = colonPortRE.ReplaceAllString(query, " port")
	return query
}
