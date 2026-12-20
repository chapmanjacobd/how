package search

import (
	"regexp"
	"strings"
)

var mediaGroups = [][]string{
	{"image", "images", "photo", "photos", "picture", "pictures", "png", "jpg", "jpeg", "gif", "webp", "avif"},
	{"video", "videos", "movie", "movies", "film", "films", "mp4", "mkv", "webm"},
	{"audio", "audios", "sound", "sounds", "music", "mp3", "wav", "flac"},
	{"pdf", "pdfs"},
}

func mediaGroupsInQuery(queryWords map[string]bool) [][]string {
	var groups [][]string
	for _, group := range mediaGroups {
		for _, word := range group {
			if queryWords[word] {
				groups = append(groups, group)
				break
			}
		}
	}
	return groups
}

// commonCommands limits the title boost to commands a user is likely to name.
// Without it, obscure pages such as "ports" or "mpicc" win queries that
// merely contain an English word matching their title.
var commonCommands = map[string]bool{
	"7z": true, "afplay": true, "apt": true, "awk": true, "base64": true, "cargo": true,
	"cat": true, "cd": true, "chmod": true, "chown": true, "chsh": true,
	"cp": true, "dd": true, "defaults": true, "fallocate": true, "mkfile": true, "mkfs": true, "time": true,
	"curl": true, "cut": true, "date": true, "df": true, "dig": true, "xclip": true,
	"diff": true, "dns-sd": true, "docker": true, "du": true, "export": true, "ffmpeg": true, "ffprobe": true,
	"find": true, "free": true, "fuser": true, "git": true, "go": true, "gofmt": true,
	"gpg": true, "grep": true, "gunzip": true, "gzip": true, "head": true,
	"ip":  true,
	"jot": true, "journalctl": true, "jq": true, "kill": true, "killall": true, "ln": true,
	"lsof": true, "ls": true, "less": true, "magick": true, "make": true, "mkdir": true,
	"mount": true, "mpv": true, "mv": true, "nc": true, "nmap": true,
	"nmcli": true, "npm": true, "open": true, "osascript": true, "pwgen": true, "qrencode": true, "sleep": true, "source": true,
	"openssl": true, "passwd": true, "pgrep": true, "ping": true, "pip": true,
	"pkill": true, "printf": true, "ps": true, "python": true, "readlink": true, "rm": true,
	"rmdir": true, "rsync": true, "scp": true, "sed": true, "sha256sum": true,
	"shuf":   true,
	"sample": true, "sips": true, "sort": true, "ss": true, "ssh": true, "stat": true, "syncthing": true, "systemctl": true,
	"tail": true, "tar": true, "tcpdump": true, "top": true, "touch": true, "trash-put": true,
	"traceroute": true, "tr": true, "umount": true, "uniq": true, "unzip": true,
	"uptime": true, "useradd": true, "uuidgen": true, "wc": true, "zip": true,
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
	"view":       {"show", "list"},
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

func queryStartsWithCommand(queryLower, prefix string) bool {
	if strings.HasPrefix(queryLower, prefix) {
		return true
	}
	for _, verb := range []string{"list ", "show ", "display ", "print "} {
		if strings.HasPrefix(queryLower, verb+prefix) {
			return true
		}
	}
	queryWords := wordList(queryLower)
	prefixWords := wordList(prefix)
	if len(prefixWords) == 0 || len(queryWords) < len(prefixWords) {
		return false
	}
	for i, word := range prefixWords {
		if queryWords[i] != word {
			return false
		}
	}
	return true
}

// asksToList reports whether a query uses a verb that asks for a listing.
// Container-list boosts should not fire for "stop all containers".
func asksToList(queryLower string) bool {
	for _, verb := range []string{"list ", "show ", "display ", "view ", "print ", "what ", "which "} {
		if strings.HasPrefix(queryLower, verb) {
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
	quotedCommandRE   = regexp.MustCompile(`(?i)\b(run|execute|invoke|call|use)\s+(['"])([^'"]+)`)
	numberTokenRE     = regexp.MustCompile(`^\d+(?:\.\d+)?(?:[a-z]{1,3})?$`)
	fileExtRE         = regexp.MustCompile(`\.[A-Za-z0-9]{1,5}$`)
	sizeTokenRE       = regexp.MustCompile(`(?i)\b\d+(?:\.\d+)?\s*(?:[kmgt]i?b?|bytes?)\b`)
	renameExtensionRE = regexp.MustCompile(`(?i)\brename\s+(?:all\s+)?(?:\*?\.?)([a-z0-9]+)\s+files?\s+(?:to|as)\s+(?:\*?\.?)([a-z0-9]+)\b`)
	conversionRE      = regexp.MustCompile(`(?i)\bconvert\s+(?:a\s+|an\s+|the\s+)?([a-z0-9]+)\s+(?:to|into|as)\s+([a-z0-9]+)\b`)
	compoundHintRE    = regexp.MustCompile(`(?i)\b[a-z][a-z0-9]*(?:-[a-z0-9]+)+\b`)
)

// conversionPair returns the source and target of an explicit
// "convert X to Y" request. Query order is otherwise lost to the bag-of-words
// ranker, so conversion recipes use it to prefer the matching direction.
func conversionPair(queryLower string) (string, string, bool) {
	match := conversionRE.FindStringSubmatch(queryLower)
	if len(match) != 3 {
		return "", "", false
	}
	return match[1], match[2], true
}

// fileExtensionHints extracts extensions such as tar or png from queries that
// ask how to process that kind of file, so the matching command family gets a
// small boost.
func fileExtensionHints(query string) []string {
	action := false
	for _, word := range wordList(query) {
		switch word {
		case "create", "make", "extract", "unpack", "decompress", "convert":
			action = true
		}
	}
	if !action {
		return nil
	}

	var hints []string
	for _, field := range strings.Fields(query) {
		token := strings.Trim(field, `"'()[]{}.,;:`)
		match := fileExtRE.FindString(token)
		if match == "" {
			continue
		}
		extension := strings.TrimPrefix(match, ".")
		if len(extension) < 2 || containsValue(hints, extension) {
			continue
		}
		hints = append(hints, extension)
	}
	return hints
}

func queryCompoundHints(query string) []string {
	matches := compoundHintRE.FindAllString(strings.ToLower(query), -1)
	var hints []string
	for _, match := range matches {
		if !containsValue(hints, match) {
			hints = append(hints, match)
		}
	}
	return hints
}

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
	return stripQueryValues(query, false)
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
	return stripQueryValues(query, true)
}

func stripQueryValues(query string, stripRename bool) string {
	q := urlTokenRE.ReplaceAllString(query, " ")
	q = preserveQuotedCommands(q)
	q = quotedTokenRE.ReplaceAllString(q, " ")
	q = stripVerbPhrase(q, "replace", "with")
	if stripRename {
		q = stripVerbPhrase(q, "rename", "to")
	}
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

func preserveQuotedCommands(query string) string {
	return quotedCommandRE.ReplaceAllStringFunc(query, func(match string) string {
		parts := quotedCommandRE.FindStringSubmatch(match)
		if len(parts) != 4 {
			return match
		}
		fields := strings.Fields(parts[3])
		if len(fields) == 0 || !isCommandWord(fields[0]) {
			return match
		}
		return parts[1] + " " + parts[3]
	})
}

func quotedCommandText(query string) string {
	parts := quotedCommandRE.FindStringSubmatch(query)
	if len(parts) != 4 {
		return ""
	}
	fields := strings.Fields(parts[3])
	if len(fields) == 0 || !isCommandWord(fields[0]) {
		return ""
	}
	return strings.ToLower(strings.Join(fields, " "))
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

// semanticQuery removes concrete port numbers. A specific port such as 8080
// otherwise pulls semantic search toward examples that happen to mention that
// number, while the useful match is the general "which process uses a port"
// entry.
func semanticQuery(query string) string {
	query = portNumberRE.ReplaceAllString(query, "port")
	query = colonPortRE.ReplaceAllString(query, " port")
	return query
}
