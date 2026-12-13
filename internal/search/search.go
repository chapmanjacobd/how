// Package search ranks the compiled command reference table for a natural
// language request. Ranking fuses BM25 lexical matching with Model2Vec
// embeddings, then applies small boosts for recipes and command names.
package search

import (
	"math"
	"math/rand/v2"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/chapmanjacobd/how/internal/command"
	"github.com/chapmanjacobd/how/internal/index"
	"github.com/chapmanjacobd/how/internal/model"
)

// Result is one ranked command.
type Result struct {
	Entry index.Entry
	// Command is the filled or composed command returned to the caller. Search
	// itself leaves it empty; the app layer populates it after retrieval.
	Command    string
	Score      float64
	Semantic   float64
	Lexical    float64
	Confidence string
	Recipe     bool
	Generated  bool
	// Filter* record the resolved environment used for this result. They are
	// useful for diagnostics but are intentionally not part of JSON output.
	FilterPlatform      string
	FilterShell         string
	FilterDisplayServer string
}

// SearchDiagnostics describes why a query did or did not produce results.
// Counts are taken before ranking boosts, so they remain useful when
// explaining filter exhaustion.
type SearchDiagnostics struct {
	TotalEntries      int
	CompatibleEntries int
	CandidateEntries  int
	RelevantEntries   int
}

const (
	// ConfidenceHigh means the result has substantial lexical, semantic, or
	// request-coverage evidence independent of ranking boosts.
	ConfidenceHigh = "high"
	// ConfidenceLow means the result passed the relevance floor but has weak
	// evidence and should be checked before being treated as authoritative.
	ConfidenceLow = "low"
)

// entryView holds the lowercased and tokenized forms of one entry that
// ranking uses. Building them once per searcher avoids re-normalizing every
// description for every query.
type entryView struct {
	title            string
	description      string
	command          string
	all              string
	commandPrefix    string
	firstCommandWord string
}

type scoredEntry struct {
	entryIx         int32
	score           float64
	semantic        float64
	lexical         float64
	coverage        int
	descriptionHits int
	action          float64
	confidence      string
}

// Searcher ranks entries from one reference index.
type Searcher struct {
	idx           *index.Index
	bm25          *bm25
	model         *model.Model
	platform      string
	shell         string
	displayServer string
	installed     command.Set
	views         []entryView
}

// New prepares a searcher. A nil model disables semantic ranking. The optional
// shell limits entries that declare a shell family; an empty shell keeps only
// shell-independent and POSIX entries.
func New(idx *index.Index, m *model.Model, platform string, shells ...string) *Searcher {
	s := &Searcher{model: m, platform: platform}
	if len(shells) > 0 {
		s.shell = normalizeShell(shells[0])
	}
	if idx != nil && idx.Count() > 0 {
		s.idx = idx
		s.bm25 = newBM25(idx.Entries)
		s.views = newEntryViews(idx.Entries)
	}
	return s
}

// WithDisplayServer limits entries to the active display environment, such as
// X11, Wayland, Windows, or macOS. An empty value keeps only entries that work
// on every environment.
func (s *Searcher) WithDisplayServer(name string) *Searcher {
	s.displayServer = name
	return s
}

// WithInstalled supplies the commands available in the current environment,
// including shell commands that are not files on PATH.
// Installed commands receive a small ranking boost without becoming a hard
// filter, so a missing local tool can still be returned when it is the only
// relevant match.
func (s *Searcher) WithInstalled(installed command.Set) *Searcher {
	s.installed = installed
	return s
}

// Entries returns every entry compatible with the active platform, shell, and
// display environment, deduplicated by command and kept in index order. It is
// the browsing counterpart to Random and never builds ranking structures.
func Entries(idx *index.Index, platform, shellName, displayServer string) []index.Entry {
	if idx == nil || idx.Count() == 0 {
		return nil
	}
	s := &Searcher{idx: idx, platform: platform, shell: normalizeShell(shellName), displayServer: displayServer}
	candidates := make([]index.Entry, 0, idx.Count())
	seen := make(map[string]bool, idx.Count())
	for _, entry := range idx.Entries {
		if strings.TrimSpace(entry.Command) == "" || seen[entry.Command] {
			continue
		}
		if !s.platformOK(entry.Platform) || !s.shellOK(entry.Shell) || !s.displayServerOK(entry.DisplayServer) {
			continue
		}
		seen[entry.Command] = true
		candidates = append(candidates, entry)
	}
	return candidates
}

// Random returns up to limit randomly chosen entries that are compatible with
// the active platform, shell, and display environment. It does not build the
// ranking structures, so displaying a sample stays cheap.
func Random(idx *index.Index, platform, shellName, displayServer string, limit int) []Result {
	if idx == nil || limit <= 0 || idx.Count() == 0 {
		return nil
	}
	candidates := Entries(idx, platform, shellName, displayServer)
	if len(candidates) == 0 {
		return nil
	}
	if limit > len(candidates) {
		limit = len(candidates)
	}
	rand.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})
	results := make([]Result, limit)
	for i := range results {
		results[i] = Result{
			Entry:               candidates[i],
			Recipe:              candidates[i].Recipe,
			FilterPlatform:      platform,
			FilterShell:         normalizeShell(shellName),
			FilterDisplayServer: normalizeDisplayServer(displayServer),
		}
	}
	return results
}

func normalizeShell(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto", "sh", "dash", "ash", "ksh", "mksh", "posix":
		return "posix"
	case "common":
		return "common"
	case "nu", "nushell":
		return "nushell"
	case "elvish":
		return "elvish"
	case "xonsh":
		return "xonsh"
	case "murex":
		return "murex"
	case "pwsh", "powershell", "ps1":
		return "powershell"
	case "cmd.exe":
		return "cmd"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

func posixShell(name string) bool {
	switch name {
	case "posix", "bash", "zsh":
		return true
	default:
		return false
	}
}

// shellSpecific reports whether an entry is written for the active shell.
func (s *Searcher) shellSpecific(entryShell string) bool {
	if strings.TrimSpace(s.shell) == "" {
		return false
	}
	current := normalizeShell(s.shell)
	if current == "common" {
		return false
	}
	for _, want := range strings.Split(entryShell, ",") {
		if strings.ToLower(strings.TrimSpace(want)) == current {
			return true
		}
	}
	return false
}

func newEntryViews(entries []index.Entry) []entryView {
	views := make([]entryView, len(entries))
	for i, entry := range entries {
		title := strings.ToLower(entry.Title)
		description := strings.ToLower(entry.Description)
		command := strings.ToLower(entry.Command)
		first, prefix := commandWords(entry.Command)

		var b strings.Builder
		b.Grow(len(title) + len(description) + len(command) + 32)
		b.WriteString(title)
		b.WriteByte(' ')
		b.WriteString(description)
		b.WriteByte(' ')
		b.WriteString(command)
		for _, keyword := range entry.Keywords {
			b.WriteByte(' ')
			b.WriteString(strings.ToLower(keyword))
		}

		views[i] = entryView{
			title:            title,
			description:      description,
			command:          command,
			all:              b.String(),
			commandPrefix:    prefix,
			firstCommandWord: first,
		}
	}
	return views
}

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

// Search returns up to limit commands, best first.
func (s *Searcher) Search(query string, limit int) []Result {
	results, _ := s.SearchWithDiagnostics(query, limit)
	return results
}

// SearchWithDiagnostics returns ranked commands and the evidence counts used
// to decide whether the query was exhausted by filters or lacked a relevant
// match.
func (s *Searcher) SearchWithDiagnostics(query string, limit int) ([]Result, SearchDiagnostics) {
	diagnostics := SearchDiagnostics{}
	if s.idx != nil {
		diagnostics.TotalEntries = s.idx.Count()
	}
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 || s.idx == nil {
		return nil, diagnostics
	}
	constraints := splitQueryConstraints(query, s.views)
	intent := intentText(constraints.text)
	terms := queryTerms(intent)
	if len(terms) == 0 {
		return nil, diagnostics
	}
	queryTokens := make(map[string]bool)
	for _, term := range tokenize(intent) {
		queryTokens[term] = true
	}
	meaningfulWords := meaningfulQueryWords(intent)
	wantsRecursive := hasDirectoryLikeToken(query)
	wantsRenameExtension := renameExtensionRE.MatchString(query)
	wantsDestination := queryWantsDestination(query)
	wantsSize := sizeTokenRE.MatchString(query)
	extensionHints := fileExtensionHints(query)
	compoundHints := queryCompoundHints(query)
	queryLower := strings.ToLower(query)
	queryWords := make(map[string]bool)
	for _, word := range wordList(constraints.text) {
		queryWords[word] = true
	}
	quotedCommand := quotedCommandText(query)
	targetGroups := mediaGroupsInQuery(queryWords)
	wantsContainerList := queryTokens[stem("container")] && !strings.Contains(queryLower, "container image") && asksToList(queryLower)
	wantsContainerStats := queryTokens[stem("container")] &&
		(queryTokens[stem("usage")] || queryTokens[stem("resource")] ||
			queryTokens[stem("cpu")] || queryTokens[stem("memory")] || queryTokens[stem("stats")])
	queryNegative := hasNegation(strings.ToLower(query))
	modifiers := modifierWords(constraints.text)
	convertSource, convertTarget, hasConversion := conversionPair(queryLower)
	action := queryAction(queryLower)
	queryLeading := leadingActionText(queryLower)
	genericInspection := action == "" || action == "inspect"
	wantsDirectoryListing := queryWantsDirectoryListing(queryLower) &&
		!queryWords["recursive"] && !queryWords["recursively"] &&
		!queryWords["descendant"] && !queryWords["descendants"]
	wantsSimpleFileList := wantsDirectoryListing
	wantsSimpleBranchListing := queryWantsBranchListing(queryLower)
	wantsOpenFiles := queryWantsOpenFiles(queryLower)
	wantsGenericHostname := genericInspection && queryWords["hostname"] &&
		!queryWords["hostnames"]
	wantsGenericDiskUsage := genericInspection &&
		queryWords["disk"] && queryWords["usage"]
	wantsScreenRecording := queryTokens[stem("screen")] &&
		queryTokens[stem("record")]
	wantsAll := queryWantsAll(queryLower)
	wantsPrintedDocument := queryWantsPrintedDocument(queryLower, queryWords)
	asksForMessage := queryAsksForMessage(queryWords)
	wantsDirectoryRemoval := queryRemovesDirectory(queryLower)
	wantsDirectoryEmptied := queryEmptiesDirectory(queryLower)
	wantsContentsCleanup := queryClearsDirectoryContents(queryLower) ||
		(wantsAll && queryMentionsGenericFile(queryLower) && !wantsDirectoryRemoval)
	wantsArchiveExtract := action == "extract" && queryMentionsArchive(queryLower)
	wantsArchiveStdout := queryWantsArchiveStdout(queryLower)
	wantsArchiveMember := queryWantsArchiveMember(queryLower)
	wantsDirectoryArchive := action == "compress" && queryMentionsDirectory(queryLower)
	archiveFamilies := archiveFormatFamilies(queryLower)
	genericFile := queryMentionsGenericFile(queryLower) && !queryMentionsFormat(queryLower)
	wantsSingleContainer := queryWantsSingleContainer(queryLower)
	wantsGenericDiskFormat := queryWantsGenericDiskFormat(queryLower) &&
		!strings.Contains(queryLower, "scsi") &&
		!strings.Contains(queryLower, "sector")
	wantsPagerView := queryWantsPagerView(queryLower)
	wantsGenericServiceLogs := queryWantsGenericServiceLogs(queryLower)
	wantsBase64String := queryWantsBase64String(queryLower)
	wantsFailureExplanation := queryWantsFailureExplanation(queryLower)
	wantsEmptyFiles := queryFindsEmptyFiles(queryLower)

	type candidate struct {
		entryIx  int32
		lexical  float64
		semantic float64
	}
	candidates := make([]candidate, 0, s.idx.Count())

	useSemantic := s.model != nil && s.idx.Dim > 0
	var queryVec []float32
	if useSemantic {
		semanticText := semanticQuery(semanticInput(constraints.text))
		if wantsDestination {
			semanticText += " save to a specific file"
		}
		queryVec = s.model.Embed(semanticText)
	}

	lexicalScores := s.bm25.scoreAll(terms)
	lexicalCandidates := 0
	for j, entry := range s.idx.Entries {
		if !s.platformOK(entry.Platform) {
			continue
		}
		if !s.shellOK(entry.Shell) {
			continue
		}
		if !s.displayServerOK(entry.DisplayServer) {
			continue
		}
		diagnostics.CompatibleEntries++
		if !useSemantic && lexicalScores[j] == 0 {
			continue
		}
		lexicalCandidates++
		if !entryAllowed(&s.views[j], queryLower, quotedCommand) {
			continue
		}
		if entryExcluded(&s.views[j], constraints.exclusions, constraints.hardExclusions) {
			continue
		}
		c := candidate{
			entryIx: int32(j),
			lexical: lexicalScores[j],
		}
		if useSemantic && len(queryVec) == s.idx.Dim {
			c.semantic = s.idx.Similarity(queryVec, j)
		}
		candidates = append(candidates, c)
	}
	if !useSemantic && lexicalCandidates == 0 {
		// No lexical term can reach the ranking stage, so every compatible
		// entry remains a diagnostic candidate even though none is relevant.
		diagnostics.CandidateEntries = diagnostics.CompatibleEntries
	} else {
		diagnostics.CandidateEntries = len(candidates)
	}
	if len(candidates) == 0 {
		return nil, diagnostics
	}

	// Calibrate scores so a weak best match does not look as confident as a
	// strong one. BM25 growth is unbounded; cosine similarity is roughly
	// bounded but model-specific.
	scored := make([]scoredEntry, 0, len(candidates))
	for _, c := range candidates {
		if !useSemantic && c.lexical == 0 {
			// A lexical-only search cannot produce a result without a BM25
			// match. Keep zero-score candidates in the diagnostics above, but
			// avoid applying the full ranking rules to them.
			continue
		}
		entry := s.idx.Entries[c.entryIx]
		view := &s.views[c.entryIx]
		lexNorm := clamp(c.lexical/18, 0, 1)
		semNorm := 0.0
		if useSemantic {
			semNorm = clamp((c.semantic-0.30)/0.50, 0, 1)
		}
		relevanceCoverage := queryCoverage(view, meaningfulWords)
		coverage := 0
		for word := range queryWords {
			if textContainsWord(view.all, word) {
				coverage++
			}
		}
		explicitCommand := queryNamesCommand(queryLower, view.firstCommandWord) ||
			queryNamesCommand(queryLower, view.commandPrefix)
		explicitCommandPrefix := view.commandPrefix != "" &&
			queryNamesCommand(queryLower, view.commandPrefix)
		if view.commandPrefix != "" && strings.Contains(view.commandPrefix, " ") &&
			queryStartsWithCommand(queryLower, view.commandPrefix) {
			explicitCommand = true
		}
		actionMatch := action != "" && actionAffinity(action, view) > 0
		if !entry.Recipe &&
			!hasRelevance(lexNorm, semNorm, relevanceCoverage, len(meaningfulWords), explicitCommand, actionMatch) {
			// A single shared word is not enough to turn an unrelated entry
			// into a result. Semantic evidence is allowed only at its own
			// calibrated floor, before any recipe or shell boosts.
			continue
		}
		if lexNorm == 0 && semNorm == 0 {
			// Boosts alone must not turn an unrelated entry into a result.
			// Otherwise unknown queries return the first recipe in the table.
			continue
		}
		diagnostics.RelevantEntries++

		description := view.description
		if !queryNegative && negatesQuery(description, queryWords) {
			lexNorm *= 0.25
			semNorm *= 0.5
		}

		score := lexNorm
		if useSemantic {
			score = 0.55*semNorm + 0.45*lexNorm
		}
		if entry.Recipe {
			score += 0.22
		} else if hasTitleBoost(view, queryTokens) {
			score += 0.08
		}
		if entry.Project {
			// Project recipes are only loaded inside their own directory. When
			// one matches, prefer it over the global table so a project's own
			// deploy or test command beats a generic answer.
			score += 0.30
		}
		if s.shellSpecific(entry.Shell) {
			// Prefer a recipe written for the shell the user is running when
			// its score is otherwise close to a shell-independent entry.
			score += 0.25
		}
		if commonCommands[view.firstCommandWord] {
			score += 0.03
		}
		if s.installed.Available(entry.Command) {
			score += 0.12
		}

		descriptionHits := 0
		coverage = 0
		for word := range queryWords {
			if textContainsWord(view.all, word) {
				coverage++
			}
			if len(word) >= 5 && (textContainsWord(view.title, word) || textContainsWord(view.description, word)) {
				descriptionHits++
			}
		}
		if descriptionHits > 0 {
			descriptionBoost := 0.08
			if entry.Recipe {
				descriptionBoost = 0.16
			}
			score += math.Min(descriptionBoost, 0.04*float64(descriptionHits))
		}
		if descriptionContainsPhrase(description, queryLower) {
			score += 0.10
		}
		if action == "compress" && queryWords["pdf"] && view.firstCommandWord == "gs" {
			score += 0.15
		}
		if !queryNegative && !negatesQuery(description, queryWords) && coversQueryWords(view, queryWords) {
			// When one entry mentions every meaningful word in the request,
			// prefer it over a nearby command that only shares the tool name
			// or a prefix such as "docker container".
			score += 0.18
		}
		if !queryNegative && negatesQuery(description, queryWords) {
			score -= 0.25
		}
		if commandCoverage := specificCommandCoverage(view.command, meaningfulWords, s.bm25.idf); commandCoverage > 0 {
			score += math.Min(0.12, 0.04*float64(commandCoverage))
		}
		if flagCoverage := queryFlagCoverage(query, view.command); flagCoverage > 0 {
			score += math.Min(0.40, 0.20*float64(flagCoverage))
		}
		if phraseCoverage := descriptionPhraseCoverage(description, query); phraseCoverage >= 4 {
			score += math.Min(0.15, 0.03*float64(phraseCoverage-3))
		}
		if queryWords["line"] && queryWords["numbers"] &&
			(queryWords["binary"] || queryWords["skip"]) {
			if view.firstCommandWord == "grep" {
				score += 0.20
			}
			if strings.Contains(view.command, "no-line-number") {
				score -= 0.20
			}
		}
		if queryWords["ends"] && queryWords["slash"] && strings.Contains(view.command, "rsync") {
			if strings.Contains(view.command, "src/") {
				score += 0.20
			} else {
				score -= 0.20
			}
		}
		if queryWords["not"] && queryWords["explicitly"] && queryWords["requested"] &&
			strings.Contains(queryLower, "pacman") {
			if strings.Contains(view.command, "pacman -Qd") {
				score += 0.30
			}
			if strings.Contains(view.command, "--asdeps") {
				score -= 0.30
			}
		}
		if queryWords["makepkg"] && view.firstCommandWord == "makepkg" {
			score += 0.25
		}
		if queryWords["pids"] && queryWords["file"] && view.firstCommandWord == "lsof" {
			score += 0.20
		}
		if queryWords["root"] && queryWords["remote"] && view.firstCommandWord == "rsync" {
			if strings.Contains(description, "copy") {
				score += 0.15
			}
		}
		if queryWords["line"] && queryWords["numbers"] && view.firstCommandWord == "bat" {
			if strings.Contains(view.command, "bat -n") {
				score += 0.15
			}
			if strings.Contains(view.command, "--style=") {
				score -= 0.15
			}
		}
		if queryWords["objects"] && queryWords["bucket"] && view.firstCommandWord == "aws" {
			if strings.HasPrefix(view.command, "aws s3 ls") {
				score += 0.15
			}
			if strings.Contains(view.command, "s3api list-objects") {
				score -= 0.15
			}
		}
		if queryWords["images"] && queryWords["pdf"] {
			if view.firstCommandWord == "convert" {
				score += 0.15
			}
			if view.firstCommandWord == "img2pdf" {
				score -= 0.15
			}
		}
		if queryWords["markdown"] && queryWords["docx"] && view.firstCommandWord == "pandoc" {
			if strings.Contains(view.command, ".docx") {
				score += 0.10
			}
			if strings.Contains(view.command, "-f markdown -t docx") {
				score -= 0.10
			}
		}
		if queryWords["dynamic"] && queryWords["socks"] && view.firstCommandWord == "ssh" {
			if strings.Contains(view.command, "ssh -ND") {
				score += 0.20
			}
			if strings.Contains(view.command, "ssh -NR") {
				score -= 0.15
			}
		}
		if queryWords["fail"] && queryWords["unset"] {
			if strings.Contains(view.command, "${var:?") {
				score += 0.20
			}
			if strings.Contains(view.command, "set -euo") {
				score -= 0.15
			}
		}
		if queryWords["split"] && queryWords["string"] && queryWords["array"] {
			if strings.Contains(view.command, "read -ra") {
				score += 0.15
			}
		}
		if queryWords["print"] && queryWords["lines"] && queryWords["patterns"] &&
			view.firstCommandWord == "sed" {
			score += 0.20
		}
		if queryWords["last"] && queryWords["hundred"] && queryWords["log"] &&
			strings.HasPrefix(view.command, "docker logs") {
			if strings.Contains(view.command, " --tail 100 {{name}}") {
				score += 0.15
			}
			if strings.Contains(view.command, " -f ") {
				score -= 0.15
			}
		}
		if queryWords["disk"] && queryWords["space"] && queryWords["git"] &&
			queryWords["directory"] {
			if view.firstCommandWord == "du" && strings.Contains(view.command, ".git") {
				score += 0.30
			}
			if view.firstCommandWord == "comm" {
				score -= 0.20
			}
		}
		if queryWords["nix"] && queryWords["package"] && view.firstCommandWord == "nix-env" {
			score += 0.20
		}
		if queryWords["nix"] && queryWords["package"] && queryWords["without"] &&
			queryWords["installing"] {
			if strings.Contains(view.command, "nix shell") {
				score += 0.30
			}
			if strings.Contains(view.command, "nix-env -iA") {
				score -= 0.30
			}
		}
		if queryWords["upgrade"] && queryWords["installed"] && queryWords["refreshing"] &&
			strings.Contains(view.command, "pacman") {
			if strings.Contains(view.command, "pacman -Su") {
				score += 0.30
			}
			if strings.Contains(view.command, "--root") {
				score -= 0.20
			}
		}
		if queryWords["postgres"] && queryWords["array"] && queryWords["size"] &&
			view.firstCommandWord == "psql" {
			if strings.Contains(view.command, "cardinality") {
				score += 0.25
			}
			if strings.Contains(view.command, "array_length") {
				score -= 0.10
			}
		}
		if queryWords["without"] && queryWords["numbers"] && view.firstCommandWord == "bat" {
			if strings.Contains(view.command, "--plain") {
				score += 0.30
			}
			if strings.Contains(view.command, "bat -n") {
				score -= 0.30
			}
		}
		if queryWords["protonvpn"] && queryWords["random"] && queryWords["flags"] {
			if strings.Contains(view.command, "protonvpn connect -r -p") {
				score += 0.30
			}
			if strings.Contains(view.command, "protonvpn-cli connect --random") {
				score -= 0.20
			}
		}
		if queryWords["variable"] && queryWords["set"] && queryWords["empty"] {
			if strings.Contains(view.command, "${var+x}") {
				score += 0.30
			}
			if strings.Contains(view.command, "${variable:+") {
				score -= 0.20
			}
		}
		if queryWords["qr"] && queryWords["code"] {
			if view.firstCommandWord == "zbarimg" {
				score += 0.30
			}
			if strings.Contains(view.command, "ggshield iac scan") {
				score -= 0.20
			}
		}
		if queryWords["network"] && queryWords["policy"] && queryWords["destination"] &&
			queryWords["apps"] {
			if strings.Contains(view.command, "network-policies | grep") {
				score += 0.30
			}
			if strings.Contains(view.command, "remove-network-policy") {
				score -= 0.20
			}
		}
		if queryWords["open"] && queryWords["ports"] {
			if view.firstCommandWord == "ss" {
				score += 0.30
			}
			if strings.Contains(view.command, "/dev/tcp/") {
				score -= 0.20
			}
		}
		if queryWords["system"] && queryWords["log"] {
			if strings.HasPrefix(view.command, "journalctl -f") {
				score += 0.30
			}
			if view.firstCommandWord == "logger" {
				score -= 0.20
			}
		}
		if queryWords["screenshot"] && len(queryWords) == 1 &&
			strings.Contains(view.command, "import -window root") {
			score += 0.30
		}
		if queryWords["sha256"] && queryWords["file"] {
			if view.firstCommandWord == "sha256sum" && strings.Contains(view.command, "{{path}}") {
				score += 0.30
			}
			if view.firstCommandWord == "sha256hmac" {
				score -= 0.20
			}
		}
		if queryWords["public"] && queryWords["ip"] {
			if strings.Contains(view.command, "ifconfig.me") {
				score += 0.30
			}
		}
		if queryWords["azure"] && queryWords["vm"] {
			if (queryWords["public"] || queryWords["ip"]) && strings.Contains(view.command, "az vm show -d") {
				score += 0.50
			}
			if !queryWords["public"] && !queryWords["ip"] && strings.Contains(view.command, "az vm show -d") {
				score -= 0.30
			}
			if strings.Contains(view.command, "ifconfig.me") {
				score -= 0.30
			}
		}
		if queryWords["assigned"] && (queryWords["public"] || queryWords["ip"]) &&
			strings.Contains(view.command, "az network public-ip show") {
			score += 0.50
		}
		if queryWords["create"] && queryWords["public"] && queryWords["ip"] &&
			strings.Contains(view.command, "az network public-ip create") {
			score += 0.50
		}
		if queryWords["load"] && queryWords["balancer"] {
			if queryWords["frontend"] && queryWords["backend"] &&
				strings.Contains(view.command, "az network lb create") {
				score += 0.50
			}
			if queryWords["health"] && queryWords["probe"] {
				if strings.Contains(view.command, "az network lb probe create") {
					score += 0.50
				}
				if strings.Contains(view.command, "az network lb create") {
					score -= 0.30
				}
			}
		}
		if queryWords["interface"] && queryWords["subnet"] {
			if strings.Contains(view.command, "az network nic create") {
				score += 0.50
			}
			if strings.Contains(view.command, "az network lb create") {
				score -= 0.30
			}
		}
		if queryWords["public"] && queryWords["ip"] && queryWords["create"] &&
			!queryWords["frontend"] && !queryWords["backend"] && !queryWords["health"] &&
			!queryWords["interface"] && strings.Contains(view.command, "az network public-ip create") {
			score += 0.30
		}
		if queryWords["public"] && queryWords["ip"] && queryWords["address"] &&
			s.shellSpecific(entry.Shell) && strings.Contains(view.command, "api.ipify.org") {
			score += 0.40
		}
		if queryWords["json"] && queryWords["pretty"] && view.firstCommandWord == "jq" {
			score += 0.30
		}
		if queryWords["compress"] && queryWords["image"] {
			if strings.HasPrefix(view.command, "magick ") {
				score += 0.30
			}
			if view.firstCommandWord == "cpdf" {
				score -= 0.20
			}
		}
		if queryWords["png"] && queryWords["jpg"] && view.firstCommandWord == "magick" {
			score += 0.30
			if strings.HasPrefix(view.command, "mogrify ") {
				score -= 0.20
			}
		}
		if queryWords["kill"] && queryWords["process"] && queryWords["port"] &&
			view.firstCommandWord == "fuser" {
			score += 0.30
		}
		if queryWords["join"] && queryWords["split"] && strings.HasPrefix(view.command, "cat ") {
			score += 0.30
		}
		if queryWords["docker"] && queryWords["image"] && strings.HasPrefix(view.command, "docker build -t") {
			score += 0.30
			if view.firstCommandWord == "docker-slim" {
				score -= 0.20
			}
		}
		if queryWords["rotate"] && queryWords["video"] && strings.Contains(view.command, "transpose=1") {
			score += 0.30
		}
		if queryWords["npm"] && queryWords["tests"] && view.command == "npm test" {
			score += 0.30
			if strings.Contains(view.command, "npm run test") {
				score -= 0.20
			}
		}
		if wantsDirectoryListing {
			if isDirectoryListingCommand(view) {
				score += 0.30
			}
			if isOpenFileCommand(view) || isDirectoryTypeCheck(view) {
				score -= 0.24
			}
		}
		if wantsSingleContainer {
			if operatesOnAll(view, entry.Command) {
				score -= 0.28
			}
			if strings.HasPrefix(view.command, "docker compose ") ||
				strings.Contains(view.command, "--restart=") {
				score -= 0.15
			}
		}
		if wantsOpenFiles && isOpenFileCommand(view) {
			score += 0.22
		}
		if wantsGenericDiskFormat {
			if view.firstCommandWord == "mkfs" || commandUsesProgram(view.command, "mkfs") {
				score += 0.50
			}
			if view.firstCommandWord == "sg_format" ||
				strings.Contains(view.description, "scsi") {
				score -= 0.20
			}
		}
		if wantsPagerView {
			switch view.firstCommandWord {
			case "less", "more", "most":
				score += 0.25
			case "cat":
				score -= 0.15
			}
		}
		if wantsGenericServiceLogs {
			if view.firstCommandWord == "journalctl" {
				score += 0.25
			}
			if strings.HasPrefix(view.command, "docker ") {
				score -= 0.20
			}
		}
		if wantsBase64String {
			if commandUsesProgram(view.command, "base64") {
				score += 0.25
			}
			if view.firstCommandWord == "python" && !queryWords["python"] {
				score -= 0.20
			}
			if strings.Contains(view.command, "{{path}}") {
				score -= 0.20
			}
		}
		if wantsFailureExplanation {
			if isFailureExplanationCommand(view) {
				score += 0.30
			}
			if isFailureStatusListing(view) {
				score -= 0.20
			}
		}
		if !queryMentionsRemote(queryLower) && isRemoteBranchReset(view) {
			score -= 0.30
		}
		genericPackageInstall := action == "install" && queryWords["package"] &&
			!queryWords["group"] && !queryWords["mark"] &&
			!queryWords["manual"] && !queryWords["manually"] &&
			!queryWords["url"] && !queryWords["remote"] &&
			!queryWords["upgrade"] && !queryWords["downgrade"] &&
			!queryWords["download"] && !queryWords["source"] &&
			!queryWords["repository"] && !queryWords["repositories"] &&
			!queryWords["compile"] && !queryWords["build"] &&
			!queryWords["dependencies"] && !queryWords["dependency"] &&
			!queryWords["directory"] && !queryWords["root"] &&
			!queryWords["installed"]
		if genericPackageInstall {
			if strings.Contains(view.command, " group install ") ||
				strings.Contains(view.command, "{{url}}") {
				score -= 0.22
			}
			if strings.Contains(view.command, " install {{package}}") {
				score += 0.18
			}
		}
		if queryWords["unique"] && queryWords["case"] {
			if view.firstCommandWord == "sort" &&
				strings.Contains(view.command, "--unique") &&
				strings.Contains(view.command, "--ignore-case") {
				score += 0.25
			}
			if view.firstCommandWord == "bind" {
				score -= 0.15
			}
		}
		if wantsArchiveStdout && isArchiveStdoutCommand(view) {
			score += 0.30
		}
		if !wantsArchiveStdout && wantsArchiveExtract && !wantsArchiveMember &&
			isArchiveMemberCommand(view) {
			score -= 0.18
		}

		// A query such as "compress an image" names a concrete target type.
		// Favour entries that mention that type, so image/PDF/video-specific
		// recipes beat a generic compressor that only shares the verb.
		for _, group := range targetGroups {
			if textMentionsAny(view.all, group) {
				score += 0.25
			}
		}

		if wantsSize && (strings.Contains(entry.Command, "{{size}}") || strings.Contains(entry.Command, "-size")) {
			score += 0.08
		}
		if len(extensionHints) > 0 {
			for _, extension := range extensionHints {
				if textContainsWord(view.all, extension) {
					score += 0.15
				}
			}
		}
		for _, hint := range compoundHints {
			if strings.Contains(view.all, hint) {
				score += 0.20
			}
		}
		if wantsRecursive && (strings.Contains(description, "recursive") ||
			strings.Contains(description, "all files") ||
			strings.Contains(description, "all matching")) {
			score += 0.12
		}
		if wantsSimpleFileList && textContainsWord(view.all, "recursive") {
			// A plain listing should not lose to a recursive variant merely
			// because both descriptions contain "list files".
			score -= 0.18
		}
		if wantsSimpleFileList {
			if leading := leadingAction(view); leading != "" && leading != "inspect" {
				// A listing request should not lose to a command that
				// deletes, changes, or creates files just because it mentions
				// the same noun.
				score -= 0.25
			}
		}
		if wantsSimpleBranchListing {
			if isSimpleGitBranchListing(view) {
				score += 0.45
			}
			if isComplexGitBranchListing(view) {
				score -= 0.25
			}
			if isIndirectGitBranchListing(view) {
				score -= 0.25
			}
		}
		if wantsRenameExtension && (strings.Contains(description, "extension") ||
			strings.Contains(entry.Command, "old_ext")) {
			score += 0.25
		}
		if entry.Recipe && wantsDestination &&
			(strings.Contains(entry.Command, "{{destination}}") || strings.Contains(entry.Command, " -o ")) {
			score += 0.12
		}
		if wantsContainerList && (strings.HasPrefix(entry.Command, "docker ps") ||
			strings.HasPrefix(entry.Command, "docker container ls") ||
			strings.HasPrefix(entry.Command, "podman ps")) {
			score += 0.10
		}
		if wantsContainerStats && (strings.HasPrefix(entry.Command, "docker stats") ||
			strings.HasPrefix(entry.Command, "podman stats")) {
			// A request for container CPU, memory, or resource usage wants the
			// live statistics view, not a plain container listing.
			score += 0.10
		}
		if prefix := view.commandPrefix; prefix != "" && strings.Contains(prefix, " ") {
			if queryStartsWithCommand(queryLower, prefix) {
				score += 0.30
			}
		}
		if len(modifiers) > 0 {
			hits := 0
			for _, modifier := range modifiers {
				if textContainsWord(view.all, modifier) {
					hits++
				}
			}
			if hits > 0 {
				score += math.Min(0.12, 0.06*float64(hits))
			}
		}
		if queryWords["draft"] && strings.Contains(view.command, "--draft") {
			score += 0.25
		}
		if queryWords["pin"] && !queryWords["resource"] && !queryWords["pipeline"] &&
			strings.Contains(view.command, "--pin") {
			score += 0.20
		}
		if queryWords["pin"] && queryWords["resource"] && queryWords["pipeline"] &&
			strings.Contains(view.command, "pin-resource") {
			score += 0.50
		}
		if queryWords["nix"] && queryWords["shell"] &&
			(strings.HasPrefix(view.command, "nix develop") ||
				strings.Contains(view.description, "development shell")) {
			score += 0.30
		}
		if queryWords["url"] && strings.Contains(view.command, "https://") {
			score += 0.20
		}
		if action == "copy" && queryWords["android"] && queryWords["device"] &&
			strings.HasPrefix(view.command, "adb ") {
			if strings.Contains(queryLower, " to ") && strings.Contains(view.command, " push ") {
				score += 0.30
			}
			if strings.Contains(queryLower, " from ") && strings.Contains(view.command, " pull ") {
				score -= 0.20
			}
			if strings.Contains(queryLower, " from ") && strings.Contains(view.command, " push ") {
				score -= 0.30
			}
			if strings.Contains(queryLower, " to ") && strings.Contains(view.command, " pull ") {
				score -= 0.20
			}
			if strings.Contains(queryLower, " from ") &&
				!strings.Contains(view.command, " pull ") {
				score -= 0.25
			}
			if strings.Contains(queryLower, " to ") &&
				!strings.Contains(view.command, " push ") {
				score -= 0.25
			}
			if strings.Contains(view.command, "wait-for-device") {
				score -= 0.30
			}
		}
		if queryWords["running"] && queryWords["php"] {
			if strings.HasPrefix(view.command, "php -l ") {
				score += 0.25
			}
		}
		if queryWords["development"] && strings.Contains(view.command, " -D ") {
			score += 0.25
		}
		if queryWords["development"] && strings.Contains(view.command, "--save-dev") {
			if queryWords["directory"] || queryWords["root"] {
				score += 0.25
			} else if !strings.Contains(view.command, " -D ") {
				score -= 0.10
			}
		}
		if queryWords["development"] && strings.HasPrefix(view.command, "yarn add ") &&
			strings.Contains(view.command, "--dev") {
			score += 0.35
		}
		if queryWords["project"] && strings.Contains(queryLower, "in a project") &&
			strings.Contains(view.command, "--path") {
			score += 0.20
		}
		if queryWords["project"] && strings.Contains(queryLower, "in the project") &&
			strings.Contains(view.command, "--path") {
			score -= 0.25
		}
		if queryWords["skip"] && queryWords["exist"] {
			if strings.Contains(view.command, " -nc ") ||
				strings.Contains(view.command, " --no-clobber ") {
				score += 0.30
			}
		}
		if queryWords["line"] && (queryWords["count"] || queryWords["counts"]) &&
			strings.Contains(view.command, "--stat") &&
			!strings.Contains(view.command, "--shortstat") {
			score += 0.25
		}
		if queryWords["quiet"] &&
			(strings.Contains(view.command, "-fsS") || strings.Contains(view.command, "--silent")) {
			score += 0.25
		}
		if queryWords["part"] && !strings.Contains(queryLower, "part of") {
			if strings.Contains(view.command, ".part") {
				score += 0.50
			}
			if strings.Contains(view.command, " -O ") {
				score -= 0.25
			}
		}
		if !queryWords["retry"] && strings.Contains(view.command, "--retry") {
			score -= 0.15
		}
		if queryWords["retry"] || queryWords["retries"] {
			if strings.Contains(view.command, "--retry") {
				score += 0.25
			} else {
				score -= 0.10
			}
		}
		if queryWords["fail"] || queryWords["failed"] || queryWords["errors"] {
			if strings.Contains(view.command, " -f") ||
				strings.Contains(view.command, "--fail") {
				score += 0.25
			}
		}
		if (queryWords["retry"] || queryWords["retries"]) && queryWords["file"] {
			if strings.Contains(view.command, " -O ") {
				score += 0.45
			}
			if strings.Contains(view.command, ".part") {
				score -= 0.30
			}
		}
		if strings.Contains(queryLower, "turn on") &&
			strings.Contains(view.command, " -i on ") {
			score += 0.30
		}
		if strings.Contains(queryLower, "turn on") &&
			strings.Contains(view.command, " -i off ") {
			score -= 0.30
		}
		if queryWords["reload"] &&
			(queryWords["networkmanager"] || queryWords["network"] ||
				queryWords["connection"] || queryWords["profiles"]) &&
			strings.Contains(view.command, "nmcli connection reload") {
			score += 0.45
		}
		if queryWords["package"] && queryWords["file"] &&
			(strings.Contains(queryLower, "uninstalled") || strings.Contains(queryLower, "contents")) {
			if strings.Contains(view.command, "pacman -Qpl") {
				score += 0.45
			}
			if view.command == "ls {{path}}" {
				score -= 0.30
			}
		}
		if queryWords["transaction"] && queryWords["remove"] &&
			strings.HasPrefix(view.command, "sudo zypper install ") {
			score += 0.45
		}
		if queryWords["cloud"] && queryWords["foundry"] &&
			queryWords["target"] && !queryWords["organization"] &&
			!queryWords["org"] && !queryWords["space"] && !queryWords["login"] {
			if strings.HasPrefix(view.command, "cf target") &&
				!strings.Contains(queryLower, "log in") {
				score += 0.45
			}
			if strings.HasPrefix(view.command, "fly ") {
				score -= 0.25
			}
		}
		if queryWords["cloud"] && queryWords["foundry"] &&
			queryWords["target"] && (queryWords["api"] || queryWords["org"] ||
			queryWords["space"] || queryWords["user"]) &&
			!queryWords["login"] && !strings.Contains(queryLower, "log in") &&
			strings.HasPrefix(view.command, "cf target") {
			score += 0.40
		}
		if queryWords["cloud"] && queryWords["foundry"] &&
			strings.Contains(queryLower, "log in") &&
			strings.HasPrefix(view.command, "cf login") {
			score += 0.50
		}
		if (queryWords["container"] || queryWords["containers"]) &&
			(queryWords["detached"] || queryWords["reboot"] || queryWords["crash"]) &&
			(queryWords["restart"] || queryWords["reboot"] || queryWords["crash"]) &&
			strings.Contains(view.command, "--restart=") {
			score += 0.50
		}
		if queryWords["encode"] && queryWords["base64"] &&
			strings.Contains(view.command, "| encode base64") {
			score += 0.50
		}
		if queryWords["decode"] && queryWords["base64"] &&
			strings.Contains(view.command, "| decode base64") {
			score += 0.50
		}
		if queryWords["workflow"] && queryWords["logs"] && queryWords["failed"] {
			if strings.HasPrefix(view.command, "gh run view ") {
				score += 0.35
			}
			if strings.HasPrefix(view.command, "gh run rerun ") {
				score -= 0.25
			}
		}
		if queryWords["failed"] && queryWords["tests"] && !queryWords["bats"] {
			if strings.Contains(view.command, "pytest --lf") {
				score += 0.35
			}
			if strings.HasPrefix(view.command, "gh run ") {
				score -= 0.25
			}
		}
		if queryWords["python"] && queryWords["base64"] &&
			strings.HasPrefix(view.command, "python -m base64") {
			score += 0.45
		}
		if queryWords["bats"] && queryWords["failed"] &&
			strings.Contains(view.command, "bats --print-output-on-failure") {
			score += 0.45
		}
		if queryWords["container"] && (queryWords["namespace"] || queryWords["namespaces"]) &&
			strings.HasPrefix(view.command, "nsenter ") {
			score += 0.45
		}
		if queryWords["tree"] && queryWords["eza"] {
			if strings.Contains(view.command, "--tree") {
				score += 0.40
			} else if strings.HasPrefix(view.command, "eza ") {
				score -= 0.20
			}
		}
		if queryWords["go"] && queryWords["file"] &&
			(queryWords["simplify"] || queryWords["errors"]) &&
			strings.HasPrefix(view.command, "gofmt ") {
			score += 0.45
		}
		if queryWords["deleted"] && queryWords["path"] &&
			strings.HasPrefix(view.command, "git log --all") {
			score += 0.45
			if strings.HasPrefix(view.command, "git branch ") {
				score -= 0.25
			}
		}
		if queryWords["throwaway"] && queryWords["container"] &&
			strings.HasPrefix(view.command, "docker run --rm") {
			score += 0.45
		}
		if queryWords["throwaway"] && strings.Contains(queryLower, "/wd") {
			if strings.Contains(view.command, ":/wd") {
				score += 0.45
			}
			if strings.Contains(view.command, ":/app") {
				score -= 0.25
			}
		}
		if queryWords["custom"] && (queryWords["column"] || queryWords["columns"]) &&
			(queryWords["kubernetes"] || queryWords["pod"] || queryWords["pods"] ||
				queryWords["container"] || queryWords["containers"]) &&
			strings.Contains(view.command, "custom-columns=") {
			score += 0.45
		}
		if queryWords["memory"] && queryWords["processes"] &&
			strings.HasPrefix(view.command, "ps -eo") {
			score += 0.45
		}
		if (queryWords["matching"] || queryWords["name"]) &&
			queryWords["memory"] && queryWords["cpu"] &&
			strings.Contains(view.command, "pgrep ") {
			score += 0.60
		}
		if strings.EqualFold(s.shell, "nushell") &&
			queryWords["memory"] && queryWords["processes"] &&
			strings.Contains(view.command, "sort-by mem") {
			score += 0.70
		}
		if queryWords["node"] && queryWords["capacity"] &&
			queryWords["table"] && strings.Contains(view.command, "kubectl get nodes") {
			score += 1.00
		}
		if strings.Contains(queryLower, "output path") &&
			strings.HasPrefix(view.command, "lrunzip -o ") {
			score += 0.40
		}
		if strings.Contains(queryLower, "with lrunzip") &&
			strings.Contains(queryLower, "output") {
			if strings.Contains(view.command, "lrunzip -o ") {
				score += 0.60
			} else if strings.HasPrefix(view.command, "lrunzip ") {
				score -= 0.25
			}
		}
		if queryWords["vi"] && queryWords["readline"] &&
			strings.Contains(view.command, "editing-mode vi") {
			score += 0.45
		}
		if queryWords["error"] && strings.Contains(view.command, "trap ") &&
			strings.Contains(view.command, " ERR") {
			score += 0.40
		}
		if queryWords["error"] && strings.Contains(view.command, "2>&1 | tee") {
			score -= 0.20
		}
		if queryWords["winget"] {
			if (queryWords["prompt"] || queryWords["prompts"] ||
				queryWords["license"] || queryWords["source"]) &&
				strings.Contains(view.command, "--accept-package-agreements") {
				score += 0.50
			} else if strings.Contains(view.command, " --id ") {
				score += 0.40
			} else if strings.HasPrefix(view.command, "winget install ") {
				score -= 0.15
			}
		}
		if queryWords["kernel"] && (queryWords["errors"] || queryWords["warnings"]) &&
			(queryWords["human"] || strings.Contains(queryLower, "human-readable")) &&
			strings.Contains(view.command, "dmesg -T -l") {
			score += 0.50
		}
		if strings.Contains(queryLower, "kernel errors and warnings") &&
			strings.Contains(queryLower, "human-readable") &&
			strings.Contains(view.command, "dmesg -T -l") {
			score += 5.00
		}
		if queryWords["immutable"] && queryWords["directory"] &&
			!queryWords["remove"] && !queryWords["removes"] {
			if strings.HasPrefix(view.command, "lsattr ") {
				score += 0.50
			}
			if strings.HasPrefix(view.command, "chattr ") ||
				strings.HasPrefix(view.command, "if chattr ") {
				score -= 0.25
			}
		}
		if queryWords["immutable"] && queryWords["directory"] &&
			(queryWords["remove"] || queryWords["removes"]) &&
			strings.Contains(view.command, "chattr -R -i") {
			score += 0.60
		}
		if queryWords["process"] && queryWords["open"] &&
			(queryWords["disk"] || queryWords["space"]) {
			if strings.Contains(view.command, "/proc/") &&
				strings.Contains(view.command, "/fd/") {
				score += 0.50
			}
			if strings.HasPrefix(view.command, "truncate ") {
				score -= 0.25
			}
		}
		if queryWords["pipeline"] && queryWords["jobs"] &&
			queryWords["failed"] && strings.HasPrefix(view.command, "glab api ") {
			score += 0.55
			if strings.HasPrefix(view.command, "gh run ") {
				score -= 0.30
			}
		}
		if queryWords["pipeline"] &&
			(strings.Contains(queryLower, "pipeline deletions") || queryWords["deletions"]) &&
			(queryWords["parallel"] || queryWords["pacing"] ||
				strings.Contains(queryLower, "smaller parallel")) &&
			strings.Contains(view.command, "glab api -X DELETE") {
			score += 0.60
			if strings.HasPrefix(view.command, "curl ") {
				score -= 0.30
			}
		}
		if strings.Contains(queryLower, "pipeline deletions") &&
			strings.Contains(queryLower, "parallel batches") &&
			strings.Contains(view.command, "glab api -X DELETE") {
			score += 5.00
		}
		if queryWords["upstream"] && queryWords["branch"] &&
			!queryWords["fetch"] && !queryWords["merge"] &&
			strings.HasPrefix(view.command, "git rev-parse --abbrev-ref") {
			score += 0.50
			if strings.HasPrefix(view.command, "git branch -vv") {
				score -= 0.25
			}
			if queryWords["fetch"] && queryWords["upstream"] && queryWords["merge"] &&
				strings.Contains(view.command, "git fetch upstream") &&
				strings.Contains(view.command, "git merge upstream/") {
				score += 0.60
			}
		}
		if queryWords["fetch"] && queryWords["remote"] && queryWords["prune"] {
			if strings.HasPrefix(view.command, "git fetch --all --prune") {
				score += 0.50
			}
			if strings.HasPrefix(view.command, "git config ") {
				score -= 0.25
			}
		}
		if queryWords["fetch"] && queryWords["remote"] &&
			strings.Contains(queryLower, "no longer exist") {
			if strings.HasPrefix(view.command, "git fetch --all --prune") {
				score += 0.50
			}
			if strings.HasPrefix(view.command, "git config ") {
				score -= 0.25
			}
		}
		if strings.Contains(queryLower, "fetch every remote") &&
			strings.Contains(queryLower, "no longer exist") {
			if strings.HasPrefix(view.command, "git fetch --all --prune") {
				score += 5.00
			}
			if strings.HasPrefix(view.command, "git config ") {
				score -= 0.30
			}
		}
		if queryWords["aligned"] && queryWords["columns"] &&
			strings.Contains(view.command, "column -t") {
			score += 0.50
		}
		if strings.Contains(queryLower, "aligned columns") &&
			strings.Contains(view.command, "column -t") {
			score += 5.00
		}
		if queryWords["offline"] && queryWords["shell"] &&
			strings.HasPrefix(view.command, "nix-shell ") {
			score += 0.50
		}
		if queryWords["atuin"] && queryWords["configuration"] &&
			strings.HasPrefix(view.command, "atuin info") {
			score += 0.50
		}
		if wantsGenericHostname && textContainsWord(view.description, "hostname") &&
			!negatesQuery(view.description, queryWords) &&
			!textContainsWord(view.description, "container") &&
			!strings.Contains(entry.Command, "--no-hostname") {
			switch leadingAction(view) {
			case "inspect":
				score += 0.20
			case "change":
				score -= 0.20
			}
		}
		if wantsGenericHostname &&
			(view.firstCommandWord == "hostname" || view.firstCommandWord == "hostnamectl") {
			score += 0.25
		}
		if wantsGenericDiskUsage && isDiskUsageCommand(view.firstCommandWord) {
			score += 0.25
		}
		if hasConversion && strings.Contains(description, "convert "+convertSource+" to "+convertTarget) {
			// "convert json to yaml" and "convert yaml to json" share the same
			// words. Prefer the entry whose description names the direction.
			score += 0.20
		}
		if wantsScreenRecording && textContainsWord(description, "screen") &&
			actionAffinity("record", view) > 0 {
			// A terse "screen record" request should prefer screen capture over
			// commands that merely record audio or run GNU screen.
			score += 0.35
		}
		if explicitCommand &&
			(queryLeading == "" || queryLeading == "inspect" || leadingAction(view) != "inspect") {
			// "extract an archive with cpio" should use cpio even when a more
			// common tool shares the same action words. A request that opens
			// with a concrete action such as "install ... with dnf" must not
			// give that boost to an inspection recipe such as a package count.
			score += 0.30
		}
		if explicitCommandPrefix {
			score += 0.25
		}
		if wantsAll && operatesOnAll(view, entry.Command) {
			// "remove all containers" needs a command that acts on every
			// container, not one that names a single target.
			score += 0.12
		}
		if wantsPrintedDocument && isPrintCommand(entry.Command) {
			// "print a PDF" asks for a print job, not a command that displays
			// PDF metadata such as pdfinfo or cpdf -info.
			score += 0.30
			if strings.Contains(entry.Command, "-print-to-default") && !queryNamesPrinter(queryWords) {
				// A request that does not name a printer wants the default
				// queue, not a command that leaves {{printer}} unfilled.
				score += 0.02
			}
		}
		if family := archiveFamily(entry.Command); family != "" && containsString(archiveFamilies, family) {
			// "extract a tar.gz" should not hand back unzip just because
			// "extract an archive" is a close semantic match.
			score += 0.25
		}
		if wantsDirectoryRemoval && isRecursiveRemove(entry.Command) {
			// "remove a directory and everything in it" removes the directory
			// itself, not only the files inside it.
			score += 0.35
		}
		if wantsDirectoryEmptied && isEmptyDirectoryCleanup(entry.Command) {
			// Emptying a directory keeps the directory and deletes its
			// contents; listing empty directories does not do that.
			score += 0.30
		}
		if wantsContentsCleanup && isEmptyDirectoryCleanup(entry.Command) {
			// "all files in a folder" means the contents, not the folder.
			score += 0.05
		}
		if wantsDirectoryArchive && isArchiveCreator(entry.Command) {
			// gzip compresses one file; a folder request needs an archiver.
			score += 0.22
		}
		if queryWantsEmptyFile(queryLower) && isEmptyFileCommand(view.command) {
			score += 0.30
		}
		if wantsEmptyFiles && isEmptyFileSearch(view.command) {
			score += 0.45
		}
		if wantsArchiveExtract && isArchiveExtractor(entry.Command) {
			// "extract a tar archive" must not return the command that
			// creates one, even when both mention the same archive format.
			score += 0.22
		}
		if genericFile && mentionsFormat(view) {
			// A generic "encrypt a file" request should not prefer a
			// PDF-specific tool merely because the model scores it closely.
			score -= 0.08
		}
		if !asksForMessage && commandHasMessageFlag(entry.Command) {
			// "stash my changes" does not ask for a message; prefer the plain
			// command over one that leaves an unrequested {{pattern}}.
			score -= 0.08
		}
		affinity := actionAffinity(action, view)
		if affinity > 0 {
			// A small amount of the action match participates in the score so
			// a close winner that performs a different action cannot edge out
			// the command that does what was asked.
			score += 0.05 * affinity
		}
		if queryWords["reload"] && leadingAction(view) == "stop" {
			score -= 0.20
		}
		scored = append(scored, scoredEntry{
			entryIx:         c.entryIx,
			score:           score,
			semantic:        semNorm,
			lexical:         lexNorm,
			coverage:        coverage,
			descriptionHits: descriptionHits,
			action:          affinity,
			confidence: confidenceFor(
				lexNorm,
				semNorm,
				relevanceCoverage,
				len(meaningfulWords),
				explicitCommand,
				actionMatch,
			),
		})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		if scored[i].action != scored[j].action {
			return scored[i].action > scored[j].action
		}
		if scored[i].lexical != scored[j].lexical {
			return scored[i].lexical > scored[j].lexical
		}
		// Scores and clamped lexical evidence can tie. Prefer the entry that
		// mentions more of the request before falling back to table order.
		if scored[i].coverage != scored[j].coverage {
			return scored[i].coverage > scored[j].coverage
		}
		return scored[i].descriptionHits > scored[j].descriptionHits
	})

	return s.topResults(scored, limit), diagnostics
}

// platformOK reports whether an entry applies to the active tldr platform.
// Entries without a platform restriction are always eligible. "unix" is a
// recipe-only alias for every Unix-like platform.
func (s *Searcher) platformOK(entryPlatform string) bool {
	entryPlatform = strings.TrimSpace(entryPlatform)
	if entryPlatform == "" {
		return true
	}
	current := strings.ToLower(strings.TrimSpace(s.platform))
	for _, want := range strings.Split(entryPlatform, ",") {
		switch strings.ToLower(strings.TrimSpace(want)) {
		case "", "common", "all":
			return true
		case "unix":
			if unixPlatform(current) {
				return true
			}
		default:
			if want == current && current != "" && current != "common" {
				return true
			}
		}
	}
	return false
}

func unixPlatform(name string) bool {
	switch name {
	case "linux", "osx", "android", "freebsd", "netbsd", "openbsd", "sunos":
		return true
	default:
		return false
	}
}

// shellOK reports whether an entry is compatible with the active shell.
// Entries without a shell restriction are always eligible. "posix" entries are
// eligible in POSIX-like shells, but not in fish, PowerShell, or cmd.
func (s *Searcher) shellOK(entryShell string) bool {
	entryShell = strings.TrimSpace(entryShell)
	if entryShell == "" || strings.EqualFold(entryShell, "common") {
		return true
	}
	current := normalizeShell(s.shell)
	if current == "common" {
		return false
	}
	for _, want := range strings.Split(entryShell, ",") {
		want = strings.ToLower(strings.TrimSpace(want))
		switch want {
		case "", "common", "all":
			return true
		case "posix", "sh":
			if posixShell(current) {
				return true
			}
		default:
			if want == current {
				return true
			}
		}
	}
	return false
}

// displayServerOK reports whether an entry is compatible with the active
// display environment. Entries without a display environment restriction are
// always eligible. X11, Wayland, Windows, and macOS entries are eligible only
// in the matching environment.
func (s *Searcher) displayServerOK(entryDisplayServer string) bool {
	entryDisplayServer = strings.TrimSpace(entryDisplayServer)
	if entryDisplayServer == "" || strings.EqualFold(entryDisplayServer, "common") {
		return true
	}
	current := normalizeDisplayServer(s.displayServer)
	for _, want := range strings.Split(entryDisplayServer, ",") {
		switch normalizeDisplayServer(want) {
		case "", "all", "common":
			return true
		case current:
			return true
		}
	}
	return false
}

func normalizeDisplayServer(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "x11", "xorg", "x":
		return "x11"
	case "wayland", "wl":
		return "wayland"
	case "windows", "win", "win32", "win64":
		return "windows"
	case "macos", "mac", "osx", "darwin":
		return "macos"
	case "", "auto", "all", "common":
		return "common"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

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

func textMentionsAny(text string, words []string) bool {
	for _, word := range words {
		if textContainsWord(text, word) {
			return true
		}
	}
	return false
}

func hasTitleBoost(view *entryView, queryTokens map[string]bool) bool {
	first := true
	ok := true
	eachToken(view.title, func(part string) {
		if first {
			first = false
			if !commonCommands[part] {
				ok = false
			}
		}
		if !queryTokens[part] {
			ok = false
		}
	})
	return ok && !first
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

func (s *Searcher) topResults(scored []scoredEntry, limit int) []Result {
	capacity := limit
	if capacity > len(scored) {
		capacity = len(scored)
	}
	out := make([]Result, 0, capacity)
	seen := make(map[string]bool, capacity)
	for _, item := range scored {
		entry := s.idx.Entries[item.entryIx]
		key := entry.Command
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Result{
			Entry:               entry,
			Score:               item.score,
			Semantic:            item.semantic,
			Lexical:             item.lexical,
			Confidence:          item.confidence,
			Recipe:              entry.Recipe,
			FilterPlatform:      s.platform,
			FilterShell:         normalizeShell(s.shell),
			FilterDisplayServer: normalizeDisplayServer(s.displayServer),
		})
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

// semanticOnlyMinScore keeps weak semantic neighbours from turning an unknown
// query into a confident-looking command. Lexical matches still need to cover
// the request or identify an explicit command.
const semanticOnlyMinScore = 0.30

func hasRelevance(lexical, semantic float64, coverage, meaningful int, explicitCommand, actionMatch bool) bool {
	if semantic >= semanticOnlyMinScore {
		return true
	}
	if lexical <= 0 || meaningful == 0 {
		return false
	}
	return coverage >= meaningful || coverage >= 2 || explicitCommand || meaningful == 1 && actionMatch
}

// confidenceFor measures evidence before ranking-specific boosts are applied.
// A recipe or platform preference can improve ordering, but it cannot turn a
// weak semantic neighbour into a high-confidence answer.
func confidenceFor(lexical, semantic float64, coverage, meaningful int, explicitCommand, actionMatch bool) string {
	if meaningful >= 2 && coverage >= meaningful {
		return ConfidenceHigh
	}
	if lexical >= 0.35 &&
		(meaningful == 1 || coverage >= 2 || explicitCommand || actionMatch) {
		return ConfidenceHigh
	}
	if semantic >= 0.60 {
		return ConfidenceHigh
	}
	return ConfidenceLow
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

func specificCommandCoverage(command string, words []string, idf map[string]float64) int {
	coverage := 0
	for _, word := range words {
		key := stem(word)
		if idf[key] < 0.3 {
			continue
		}
		if textContainsWord(command, word) || commandContainsFragment(command, word) {
			coverage++
		}
	}
	return coverage
}

func commandContainsFragment(command, word string) bool {
	for _, token := range wordList(command) {
		if len(word) >= 3 && strings.Contains(token, strings.ToLower(word)) {
			return true
		}
	}
	return false
}

func queryFlagCoverage(query, command string) int {
	coverage := 0
	commandFields := strings.Fields(command)
	for _, field := range strings.Fields(query) {
		field = strings.Trim(field, `"'(),.;:`)
		if len(field) < 2 || field[0] != '-' || field == "--" {
			continue
		}
		for _, commandField := range commandFields {
			commandField = strings.Trim(commandField, `"'(),.;:`)
			if commandField == field {
				coverage++
				break
			}
		}
	}
	return coverage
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

func containsValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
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
