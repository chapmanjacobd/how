// Package fill substitutes values from a natural-language request into a
// command template's {{placeholders}}.
package fill

import (
	"regexp"
	"strings"
)

var (
	urlRE        = regexp.MustCompile(`https?://[^\s"'` + "`" + `]+`)
	ipRE         = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	hostRE       = regexp.MustCompile(`(?i)\b[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*\.(?:com|org|net|io|dev|app|co|edu|gov|info|xyz|local|internal|test|example)\b`)
	portRE       = regexp.MustCompile(`(?i)\b(?:port\s+|:)(\d{1,5})\b`)
	quotedRE     = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)
	daysRE       = regexp.MustCompile(`(?i)\b(\d+)\s*(?:days?|d)\b`)
	sizeRE       = regexp.MustCompile(`(?i)\b(\d+(?:\.\d+)?)\s*([kmgt]i?b?|bytes?)\b`)
	replaceRE    = regexp.MustCompile(`(?i)\breplace\s+(.+?)\s+with\s+(.+?)(?:\s+in\s+|$)`)
	renameRE     = regexp.MustCompile(`(?i)\brename\s+(.+?)\s+to\s+(.+?)(?:\s+in\s+|$)`)
	renameExtRE  = regexp.MustCompile(`(?i)\brename\s+(?:all\s+)?(?:\*?\.?)([a-z0-9]+)\s+files?\s+(?:to|as)\s+(?:\*?\.?)([a-z0-9]+)\b`)
	patternRE    = regexp.MustCompile(`(?i)\b(?:search|grep|find)\s+for\s+(.+?)(?:\s+in\s+|$)`)
	userRE       = regexp.MustCompile(`(?i)\b(?:as|user)\s+(?:named\s+|called\s+)?([a-z_][a-z0-9_-]*)\b`)
	serviceRE    = regexp.MustCompile(`(?i)\b(?:restart|start|stop|reload|enable|disable|status)\s+(?:the\s+)?([a-z0-9][a-z0-9_.@-]*)\b`)
	serviceLogRE = regexp.MustCompile(`(?i)\b(?:logs?|journal)\s+(?:for|of)\s+([a-z0-9][a-z0-9_.@-]*)\b`)
	packageRE    = regexp.MustCompile(`(?i)\b(?:install|package|pkg)\s+(?:the\s+)?(?:package\s+)?([a-z0-9][a-z0-9_.@/+:-]*)`)
	numberRE     = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
)

type values struct {
	urls     []string
	hosts    []string
	ports    []string
	packages []string
	quoted   []string
	numbers  []string
	sizes    []string
	days     []string
	old      string
	new      string
	oldExt   string
	newExt   string
	pattern  string
	user     string
	service  string
}

// Fill replaces placeholders that can be filled confidently for a POSIX shell.
// Use FillForShell when the target shell is known.
func Fill(command, query string) string {
	return FillForShell(command, query, "")
}

// FillForShell replaces placeholders using the quoting rules of shellName.
func FillForShell(command, query, shellName string) string {
	v := extract(query)
	return replacePlaceholders(command, query, v, styleForShell(shellName))
}

func replacePlaceholders(command, query string, v values, style quoteStyle) string {
	var out strings.Builder
	for i := 0; i < len(command); {
		start := strings.Index(command[i:], "{{")
		if start < 0 {
			out.WriteString(command[i:])
			break
		}
		start += i
		out.WriteString(command[i:start])

		end := strings.Index(command[start+2:], "}}")
		if end < 0 {
			out.WriteString(command[start:])
			break
		}
		end += start + 2
		key := command[start+2 : end]
		after := end + 2

		replacement, ok := replacementFor(key, query, v)
		embedded := (start > 0 && !isSeparator(command[start-1])) ||
			(after < len(command) && !isSeparator(command[after]))
		if ok && embedded && !isExtensionKey(key) {
			// Protect templates such as {{path/to/input}}.avi from producing
			// input.mp4.avi. Only fill a standalone shell word.
			ok = false
		}
		if ok {
			if isOptionKey(key) {
				out.WriteString(replacement)
			} else {
				out.WriteString(quoteForContext(command, start, replacement, style))
			}
		} else {
			out.WriteString(command[start : end+2])
		}
		i = after
	}
	return out.String()
}

func isOptionKey(key string) bool {
	key = strings.TrimSpace(key)
	return strings.HasPrefix(key, "[") && strings.HasSuffix(key, "]")
}

func isSeparator(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' ||
		b == '\'' || b == '"' || b == ':' || b == '@' ||
		b == '/' || b == '-' || b == '+' || b == '=' ||
		b == '%' || b == '|' || b == '&' || b == ';' || b == ',' ||
		b == ')' || b == ']' || b == '}'
}

func replacementFor(key, query string, v values) (string, bool) {
	raw := strings.TrimSpace(key)
	if raw == "" {
		return "", false
	}
	if strings.Contains(raw, "|") {
		return chooseAlternative(raw, query)
	}
	if strings.Contains(raw, "...") || strings.Contains(raw, " ") {
		// A multi-value placeholder such as
		// {{path/to/file1 path/to/file2 ...}} should be edited by hand rather
		// than silently reduced to one value.
		return "", false
	}

	lower := strings.ToLower(raw)
	switch {
	case containsAny(lower, "url", "uri", "link"):
		return first(v.urls)
	case containsAny(lower, "host", "server", "domain", "remote"):
		if len(v.hosts) > 0 {
			return v.hosts[0], true
		}
		return first(v.urls)
	case strings.Contains(lower, "port"):
		return first(v.ports)
	case strings.Contains(lower, "package"):
		return first(v.packages)
	case strings.Contains(lower, "size"):
		return first(v.sizes)
	case containsAny(lower, "days", "day"):
		return first(v.days)
	case lower == "old" || lower == "from" || strings.Contains(lower, "old_string"):
		return v.old, v.old != ""
	case lower == "new" || lower == "to" || strings.Contains(lower, "new_string") || strings.Contains(lower, "replacement"):
		return v.new, v.new != ""
	case isExtensionKey(lower) && containsAny(lower, "old", "from"):
		return v.oldExt, v.oldExt != ""
	case isExtensionKey(lower) && containsAny(lower, "new", "to"):
		return v.newExt, v.newExt != ""
	case containsAny(lower, "pattern", "regex", "search", "needle", "string", "text"):
		if v.pattern != "" {
			return v.pattern, true
		}
		return first(v.quoted)
	case containsAny(lower, "service", "unit"):
		return v.service, v.service != ""
	case containsAny(lower, "username", "user", "login"):
		return v.user, v.user != ""
	case lower == "mode" || strings.Contains(lower, "_mode"):
		return first(v.numbers)
	case containsAny(lower, "count", "number", "num", "lines"):
		return first(v.numbers)
	default:
		return "", false
	}
}

func chooseAlternative(key, query string) (string, bool) {
	inner := strings.TrimSpace(key)
	if strings.HasPrefix(inner, "[") && strings.HasSuffix(inner, "]") {
		inner = inner[1 : len(inner)-1]
	}

	var options []string
	for _, option := range strings.Split(inner, "|") {
		if option = strings.TrimSpace(option); option != "" {
			options = append(options, option)
		}
	}
	if len(options) == 0 {
		return "", false
	}

	// Flag alternatives have a safe default: prefer the long spelling so the
	// output is readable. Value alternatives do not have a default; choosing
	// one silently would invent a shell, format, or destination.
	allFlags := true
	for _, option := range options {
		if !strings.HasPrefix(option, "-") {
			allFlags = false
			break
		}
	}
	if allFlags {
		for _, option := range options {
			if strings.HasPrefix(option, "--") {
				return option, true
			}
		}
		return options[0], true
	}

	for _, option := range options {
		if queryMentionsWord(query, option) {
			return option, true
		}
	}
	return "", false
}

func queryMentionsWord(query, word string) bool {
	word = strings.ToLower(strings.TrimSpace(word))
	if word == "" {
		return false
	}
	for _, field := range strings.Fields(strings.ToLower(query)) {
		token := strings.Trim(field, `"'()[]{}.,;:`)
		if token == word {
			return true
		}
	}
	return false
}

func isExtensionKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	return key == "ext" || key == "extension" ||
		strings.Contains(key, "_ext") || strings.Contains(key, "extension")
}

func containsAny(s string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

func first(values []string) (string, bool) {
	if len(values) == 0 {
		return "", false
	}
	return values[0], true
}

func extract(query string) values {
	var v values

	for _, match := range urlRE.FindAllString(query, -1) {
		v.urls = appendUnique(v.urls, strings.TrimRight(match, `"'.,;:)]}`))
	}
	v.hosts = dedupe(append(ipRE.FindAllString(query, -1), hostRE.FindAllString(query, -1)...))
	v.hosts = removeURLHosts(v.hosts, v.urls)

	for _, match := range portRE.FindAllStringSubmatch(query, -1) {
		v.ports = appendUnique(v.ports, match[1])
	}
	for _, match := range quotedRE.FindAllStringSubmatch(query, -1) {
		value := match[1]
		if value == "" {
			value = match[2]
		}
		v.quoted = appendUnique(v.quoted, value)
	}
	for _, match := range daysRE.FindAllStringSubmatch(query, -1) {
		v.days = appendUnique(v.days, match[1])
		v.numbers = appendUnique(v.numbers, match[1])
	}
	for _, match := range sizeRE.FindAllStringSubmatch(query, -1) {
		v.sizes = appendUnique(v.sizes, normalizeSize(match[1], match[2]))
	}
	for _, match := range numberRE.FindAllString(query, -1) {
		v.numbers = appendUnique(v.numbers, match)
	}

	if match := replaceRE.FindStringSubmatch(query); len(match) == 3 {
		v.old = cleanValue(match[1])
		v.new = cleanValue(match[2])
	} else if match := renameRE.FindStringSubmatch(query); len(match) == 3 {
		v.old = cleanValue(match[1])
		v.new = cleanValue(match[2])
	}
	if match := renameExtRE.FindStringSubmatch(query); len(match) == 3 {
		v.oldExt = strings.TrimPrefix(match[1], ".")
		v.newExt = strings.TrimPrefix(match[2], ".")
	}
	if match := patternRE.FindStringSubmatch(query); len(match) == 2 {
		v.pattern = cleanValue(match[1])
	}
	if v.pattern == "" && len(v.quoted) > 0 {
		v.pattern = v.quoted[0]
	}
	if match := userRE.FindStringSubmatch(query); len(match) == 2 {
		if !userStopWords[strings.ToLower(match[1])] {
			v.user = match[1]
		}
	}
	v.service = extractService(query)
	for _, match := range packageRE.FindAllStringSubmatch(query, -1) {
		name := strings.Trim(match[1], ".,;")
		if !packageStopWords[strings.ToLower(name)] {
			v.packages = appendUnique(v.packages, name)
		}
	}

	return v
}

var packageStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "python": true, "node": true, "nodejs": true,
	"go": true, "golang": true, "rust": true, "java": true, "ruby": true, "php": true,
	"javascript": true, "typescript": true, "package": true, "packages": true,
}

// userStopWords are words that can follow "user" in ordinary prose but are not
// account names. Without this filter "add a user to a group" fills {{user}}
// with "to".
var userStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "to": true, "for": true, "in": true,
	"into": true, "from": true, "with": true, "without": true, "on": true,
	"at": true, "by": true, "and": true, "or": true, "this": true, "that": true,
	"my": true, "our": true, "your": true, "their": true, "his": true, "her": true,
	"its": true, "group": true, "groups": true, "permission": true, "permissions": true,
	"account": true, "accounts": true,
}

// extractService returns the concrete service or unit named by a query such as
// "restart nginx" or "follow logs for postgresql". Generic words such as "a"
// and "service" are ignored so the placeholder stays for the user to fill in.
func extractService(query string) string {
	for _, re := range []*regexp.Regexp{serviceRE, serviceLogRE} {
		match := re.FindStringSubmatch(query)
		if len(match) != 2 {
			continue
		}
		name := strings.ToLower(match[1])
		if serviceStopWords[name] {
			continue
		}
		return match[1]
	}
	return ""
}

var serviceStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "all": true, "any": true, "each": true,
	"every": true, "my": true, "our": true, "your": true, "this": true, "that": true,
	"service": true, "services": true, "unit": true, "units": true,
	"process": true, "processes": true, "container": true, "containers": true,
	"command": true, "commands": true, "program": true, "programs": true,
	"running": true, "failed": true, "system": true,
}

func normalizeSize(number, unit string) string {
	unit = strings.ToLower(strings.ReplaceAll(unit, " ", ""))
	switch {
	case strings.HasPrefix(unit, "k"):
		return number + "k"
	case strings.HasPrefix(unit, "m"):
		return number + "M"
	case strings.HasPrefix(unit, "g"):
		return number + "G"
	case strings.HasPrefix(unit, "t"):
		return number + "T"
	case strings.HasPrefix(unit, "b"):
		return number + "c"
	default:
		return number
	}
}

func cleanValue(s string) string {
	return strings.Trim(strings.TrimSpace(s), `"'`)
}

func dedupe(values []string) []string {
	var out []string
	for _, value := range values {
		out = appendUnique(out, value)
	}
	return out
}

func appendUnique(values []string, value string) []string {
	if value == "" {
		return values
	}
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func removeURLHosts(hosts, urls []string) []string {
	var out []string
	for _, host := range hosts {
		insideURL := false
		for _, url := range urls {
			if strings.Contains(url, host) {
				insideURL = true
				break
			}
		}
		if !insideURL {
			out = append(out, host)
		}
	}
	return out
}

type quoteStyle uint8

const (
	quotePOSIX quoteStyle = iota
	quotePowerShell
	quoteCmd
)

func styleForShell(name string) quoteStyle {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "powershell", "pwsh", "ps1":
		return quotePowerShell
	case "cmd", "cmd.exe":
		return quoteCmd
	default:
		return quotePOSIX
	}
}

// quoteForContext quotes value for the shell context that contains the
// placeholder at pos. Placeholders inside double quotes are escaped so they
// cannot expand variables or commands; placeholders inside single quotes use
// the shell's standard close/escape/close sequence.
func quoteForContext(command string, pos int, value string, style quoteStyle) string {
	switch quoteAt(command, pos, style) {
	case '\'':
		switch style {
		case quotePowerShell:
			return strings.ReplaceAll(value, "'", "''")
		case quoteCmd:
			// cmd.exe does not treat single quotes as quoting.
			return value
		default:
			return strings.ReplaceAll(value, "'", `'\''`)
		}
	case '"':
		return escapeDoubleQuoted(value, style)
	default:
		return ShellQuoteFor(styleName(style), value)
	}
}

func styleName(style quoteStyle) string {
	switch style {
	case quotePowerShell:
		return "powershell"
	case quoteCmd:
		return "cmd"
	default:
		return ""
	}
}

// quoteAt returns the quote character that is open at pos, or 0.
func quoteAt(command string, pos int, style quoteStyle) byte {
	quote := byte(0)
	for i := 0; i < pos && i < len(command); i++ {
		c := command[i]
		switch style {
		case quotePowerShell:
			switch quote {
			case '\'':
				if c == '\'' {
					if i+1 < len(command) && command[i+1] == '\'' {
						i++
						continue
					}
					quote = 0
				}
			case '"':
				if c == '`' && i+1 < len(command) {
					i++
				} else if c == '"' {
					quote = 0
				}
			default:
				if c == '`' && i+1 < len(command) {
					i++
				} else if c == '\'' || c == '"' {
					quote = c
				}
			}
		case quoteCmd:
			// cmd.exe only quotes with double quotes; a caret escapes the
			// next character outside them.
			switch quote {
			case '"':
				if c == '"' {
					quote = 0
				}
			default:
				if c == '^' && i+1 < len(command) {
					i++
				} else if c == '"' {
					quote = c
				}
			}
		default:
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
			}
		}
	}
	return quote
}

func escapeDoubleQuoted(value string, style quoteStyle) string {
	if style == quoteCmd {
		return escapeCmdDoubleQuoted(value)
	}
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		switch style {
		case quotePowerShell:
			switch r {
			case '`', '$', '"':
				b.WriteByte('`')
			}
			b.WriteRune(r)
			continue
		}
		switch r {
		case '\\', '"', '$', '`':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ShellQuote quotes value for a POSIX shell when it contains unsafe
// characters.
func ShellQuote(value string) string {
	return ShellQuoteFor("", value)
}

// ShellQuoteFor quotes value using the rules of the target shell. PowerShell
// escapes a single quote inside a single-quoted string by doubling it, while
// cmd.exe uses double quotes and protects characters that cmd expands even
// inside double quotes. The cmd form targets an interactive cmd.exe command;
// batch files have a separate percent-expansion phase.
func ShellQuoteFor(shellName, value string) string {
	style := styleForShell(shellName)
	if value == "" {
		if style == quoteCmd {
			return `""`
		}
		return "''"
	}
	if style == quoteCmd {
		return quoteCmdValue(value)
	}
	safe := true
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("_@%+=:,./~^-", r) {
			safe = false
			break
		}
	}
	if safe {
		return value
	}
	switch style {
	case quotePowerShell:
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	default:
		return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
	}
}

func quoteCmdValue(value string) string {
	if value == "" {
		return `""`
	}
	if cmdSafeUnquoted(value) {
		return value
	}
	return `"` + escapeCmdDoubleQuoted(value) + `"`
}

func cmdSafeUnquoted(value string) bool {
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') &&
			(r < '0' || r > '9') && !strings.ContainsRune("_@+=:,./~-", r) {
			return false
		}
	}
	return true
}

// escapeCmdDoubleQuoted escapes a value inserted while a cmd.exe double quote
// is already open. cmd expands percent variables and delayed-expansion
// exclamations inside quotes, so those characters temporarily leave the quoted
// region and are caret-escaped. Carets and metacharacters are literal while
// quoted. Backslashes are doubled where the Windows argv parser would
// otherwise consume them before a quote.
func escapeCmdDoubleQuoted(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	backslashes := 0
	for _, r := range value {
		if r == '\\' {
			backslashes++
			continue
		}
		switch r {
		case '"':
			b.WriteString(strings.Repeat(`\`, backslashes*2+1))
			b.WriteString(`^"`)
		case '%', '!':
			b.WriteString(strings.Repeat(`\`, backslashes*2))
			b.WriteString(`"^`)
			b.WriteRune(r)
			b.WriteByte('"')
		default:
			b.WriteString(strings.Repeat(`\`, backslashes))
			b.WriteRune(r)
		}
		backslashes = 0
	}
	b.WriteString(strings.Repeat(`\`, backslashes*2))
	return b.String()
}
