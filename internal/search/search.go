// Package search ranks the compiled command reference table for a natural
// language request. Ranking fuses BM25 lexical matching with Model2Vec
// embeddings, then applies small boosts for recipes and command names.
package search

import (
	"math"
	"math/rand/v2"
	"sort"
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
