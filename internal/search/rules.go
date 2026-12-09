package search

import "strings"

var actionFamilyWords = map[string][]string{
	"remove":   {"remove", "delete", "erase", "wipe", "clear", "empty", "prune", "clean", "uninstall", "purge"},
	"stop":     {"stop", "kill", "terminate", "halt"},
	"start":    {"start", "restart", "launch", "run", "enable", "boot"},
	"compress": {"compress", "archive", "zip", "tar", "pack", "bundle"},
	"extract":  {"extract", "unpack", "decompress", "untar", "unzip"},
	"convert":  {"convert", "transcode", "transform", "resize", "scale"},
	"change":   {"change", "modify", "set", "update", "edit", "replace", "rename", "chmod", "chown", "hide"},
	"move":     {"move", "relocate"},
	"copy":     {"copy", "duplicate", "clone", "backup", "sync"},
	"create":   {"create", "make", "generate", "new", "init", "initialize", "add", "write"},
	"measure":  {"measure", "time", "benchmark", "profile"},
	"scan":     {"scan", "decode", "read", "parse"},
	"undo":     {"undo", "revert", "restore", "discard", "recover"},
	"encrypt":  {"encrypt", "cipher"},
	"decrypt":  {"decrypt", "decipher"},
	"format":   {"format", "mkfs"},
	"squash":   {"squash"},
	"rebase":   {"rebase", "merge", "cherry-pick"},
	"install":  {"install"},
	"download": {"download", "fetch"},
	"upload":   {"upload", "push"},
	"record":   {"record", "capture"},
	"connect":  {"connect", "ssh", "login"},
	"mount":    {"mount", "unmount"},
	"inspect":  {"list", "show", "display", "print", "view", "preview", "see", "find", "search", "check", "inspect", "status", "count", "info"},
}

var actionWordFamily = func() map[string]string {
	families := make(map[string]string)
	for family, words := range actionFamilyWords {
		for _, word := range words {
			families[word] = family
			if stemmed := stem(word); stemmed != word {
				families[stemmed] = family
			}
		}
	}
	return families
}()

// queryAction returns the first concrete action verb in the query, falling
// back to an inspection verb. Later words are nouns ("extract a tar archive")
// or a second verb ("find and delete"), so a concrete verb outranks inspect
// even when it appears later.
func queryAction(query string) string {
	inspect := ""
	for _, word := range wordList(query) {
		family := actionWordFamily[word]
		if family == "" {
			family = actionWordFamily[stem(word)]
		}
		if family == "" {
			continue
		}
		if family == "inspect" {
			if inspect == "" {
				inspect = family
			}
			continue
		}
		return family
	}
	return inspect
}

// queryWantsPrintedDocument reports whether a request asks for a print job
// rather than a command that displays or converts a document.
func queryWantsPrintedDocument(query string, words map[string]bool) bool {
	if !words["print"] && !words["printing"] {
		return false
	}
	for _, word := range []string{
		"information", "info", "metadata", "details", "properties", "status",
		"contents", "stdout", "output", "count", "summary",
	} {
		if words[word] {
			return false
		}
	}
	if strings.Contains(query, "to pdf") || strings.Contains(query, "into pdf") || strings.Contains(query, "as pdf") {
		return false
	}
	for _, word := range []string{
		"pdf", "pdfs", "document", "documents",
	} {
		if words[word] {
			return true
		}
	}
	return false
}

// queryNamesPrinter reports whether a request selects a particular printer.
func queryNamesPrinter(words map[string]bool) bool {
	return words["named"] || words["specific"] || words["name"]
}

// isPrintCommand reports whether a command submits a print job to a printer.
func isPrintCommand(command string) bool {
	first, _ := commandWords(command)
	switch first {
	case "lp", "lpr", "sumatrapdf", "sumatrapdf.exe", "out-printer", "print":
		return true
	case "libreoffice":
		lower := strings.ToLower(command)
		return strings.Contains(lower, " --pt ") || strings.Contains(lower, " -pt ")
	default:
		return false
	}
}

// actionAffinity reports how closely an entry's own action matches the
// query's action family. The leading verb in the description is the entry's
// action: "Preview which files would be deleted" is an inspection command,
// even though it mentions deletion later. A later mention still earns partial
// credit so commands such as "find and delete empty directories" are not
// penalised for opening with an inspection verb.
func actionAffinity(action string, view *entryView) float64 {
	if action == "" {
		return 0
	}
	firstFamily := ""
	for _, word := range wordList(view.description) {
		family := actionWordFamily[word]
		if family == "" {
			family = actionWordFamily[stem(word)]
		}
		if family == "" {
			continue
		}
		if firstFamily == "" {
			firstFamily = family
		}
		if family != action {
			continue
		}
		if firstFamily == action {
			return 1
		}
		return 0.5
	}
	return 0
}

// leadingAction returns the action family of the first action word in an
// entry's description, or an empty string when the description opens without
// one.
func leadingAction(view *entryView) string {
	return leadingActionText(view.description)
}

// leadingActionText returns the action family of the first action word in
// text. A request that opens with a concrete action should not hand its
// explicit tool boost to a recipe that opens by inspecting, such as a package
// count.
func leadingActionText(text string) string {
	for _, word := range wordList(text) {
		if family := actionWordFamily[word]; family != "" {
			return family
		}
		if family := actionWordFamily[stem(word)]; family != "" {
			return family
		}
	}
	return ""
}

// queryNamesCommand reports whether the query explicitly selects a tool, as in
// "extract an archive with cpio". A bare word such as "split" or "ip" is often
// part of the request rather than a tool choice, so only connector phrases
// count.
func queryNamesCommand(query, command string) bool {
	command = strings.ToLower(strings.TrimSpace(command))
	if len(command) < 2 {
		return false
	}
	fields := strings.Fields(strings.ToLower(query))
	for i := 0; i+1 < len(fields); i++ {
		switch strings.Trim(fields[i], `"'.,;:()[]{}`) {
		case "with", "using", "via":
			if strings.Trim(fields[i+1], `"'.,;:()[]{}`) == command {
				return true
			}
		}
	}
	return false
}

func isDiskUsageCommand(command string) bool {
	switch command {
	case "du", "dust", "ncdu":
		return true
	default:
		return false
	}
}

func queryAsksForMessage(queryWords map[string]bool) bool {
	for _, word := range []string{"message", "note", "comment", "description", "named"} {
		if queryWords[word] {
			return true
		}
	}
	return false
}

func commandHasMessageFlag(command string) bool {
	lower := " " + strings.ToLower(command) + " "
	return strings.Contains(lower, "-m '{{") || strings.Contains(lower, "-m \"{{") ||
		strings.Contains(lower, "--message")
}

var allWordSet = map[string]bool{
	"all": true, "everything": true, "every": true, "entire": true,
	"whole": true, "each": true, "both": true,
}

func queryWantsAll(query string) bool {
	for _, word := range wordList(query) {
		if allWordSet[word] {
			return true
		}
	}
	return false
}

// operatesOnAll reports whether an entry is written for bulk work: its prose
// says "all", or its command feeds the whole set into another command.
func operatesOnAll(view *entryView, command string) bool {
	if textContainsWord(view.all, "all") || textContainsWord(view.all, "everything") ||
		textContainsWord(view.all, "entire") || textContainsWord(view.all, "whole") {
		return true
	}
	lower := strings.ToLower(command)
	for _, marker := range []string{"xargs", "$(", "-delete", "--all", "prune", "find "} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return strings.Contains(lower, "*")
}

func queryMentionsDirectory(query string) bool {
	for _, word := range wordList(query) {
		switch word {
		case "directory", "directories", "folder", "folders", "dir", "dirs":
			return true
		}
	}
	return false
}

func isArchiveCreator(command string) bool {
	lower := " " + strings.ToLower(command) + " "
	switch firstCommandWord(command) {
	case "tar":
		return strings.Contains(lower, " czf ") || strings.Contains(lower, " cf ") ||
			strings.Contains(lower, " -cf ") || strings.Contains(lower, " --create ")
	case "zip":
		return strings.Contains(lower, " -r ") || strings.Contains(lower, " -er ")
	case "7z", "rar":
		return strings.Contains(lower, " a ")
	default:
		return false
	}
}

// isArchiveExtractor reports whether an archive command reads an archive
// rather than creating one.
func isArchiveExtractor(command string) bool {
	lower := " " + strings.ToLower(command) + " "
	switch firstCommandWord(command) {
	case "tar":
		fields := strings.Fields(command)
		for i, field := range fields {
			if strings.ToLower(field) != "tar" {
				continue
			}
			// Old-style tar options are a bare first argument such as `xf`
			// or `xvf`.
			if i+1 < len(fields) && !strings.HasPrefix(fields[i+1], "-") &&
				strings.HasPrefix(fields[i+1], "x") {
				return true
			}
			for _, option := range fields[i+1:] {
				switch {
				case option == "--extract" || option == "--get":
					return true
				case strings.HasPrefix(option, "-") && !strings.HasPrefix(option, "--") &&
					strings.Contains(option[1:], "x"):
					// Combined flags such as `-xf` and `-xvf` extract.
					return true
				}
			}
			return false
		}
		return false
	case "gzip":
		return strings.Contains(lower, " -d ") || strings.Contains(lower, " --decompress ")
	case "unzip", "gunzip", "unxz", "unzstd", "unrar":
		return true
	case "7z":
		return strings.Contains(lower, " x ")
	case "xz", "zstd":
		return strings.Contains(lower, " -d ")
	default:
		return false
	}
}

// archiveFormatFamilies returns the archive families named explicitly in the
// query, so "extract a tar.gz" prefers tar over the semantically similar unzip.
func archiveFormatFamilies(query string) []string {
	lower := " " + strings.ToLower(query) + " "
	var families []string
	add := func(family string) {
		for _, existing := range families {
			if existing == family {
				return
			}
		}
		families = append(families, family)
	}

	tarQuery := strings.Contains(lower, "tar.gz") || strings.Contains(lower, "tar.bz2") ||
		strings.Contains(lower, "tar.xz") || strings.Contains(lower, "tar.zst") ||
		strings.Contains(lower, ".tgz") || strings.Contains(lower, ".tbz2") ||
		strings.Contains(lower, ".txz") || strings.Contains(lower, "tar archive") ||
		strings.Contains(lower, "tar file")
	if tarQuery {
		add("tar")
	}
	switch {
	case strings.Contains(lower, ".zip") || strings.Contains(lower, "zip file") || strings.Contains(lower, "zip archive"):
		add("zip")
	case strings.Contains(lower, ".7z") || strings.Contains(lower, "7z file") || strings.Contains(lower, "7z archive"):
		add("7z")
	case strings.Contains(lower, ".rar") || strings.Contains(lower, "rar file") || strings.Contains(lower, "rar archive"):
		add("rar")
	}
	if !tarQuery {
		switch {
		case strings.Contains(lower, ".gz") || strings.Contains(lower, "gzip file"):
			add("gzip")
		case strings.Contains(lower, ".xz") || strings.Contains(lower, "xz file"):
			add("xz")
		case strings.Contains(lower, ".zst") || strings.Contains(lower, "zstd file"):
			add("zstd")
		}
	}
	return families
}

// queryMentionsArchive reports whether an extraction request names an archive
// format or container. "Extract one frame per second" is a media operation,
// not an archive operation, even though it opens with the same verb.
func queryMentionsArchive(query string) bool {
	if len(archiveFormatFamilies(query)) > 0 {
		return true
	}
	for _, word := range wordList(query) {
		switch word {
		case "archive", "archives", "tarball", "tarballs", "compressed",
			"compression", "unpack", "untar", "unzip":
			return true
		}
	}
	return false
}

func archiveFamily(command string) string {
	switch firstCommandWord(command) {
	case "tar":
		return "tar"
	case "zip", "unzip":
		return "zip"
	case "7z", "7za":
		return "7z"
	case "rar", "unrar":
		return "rar"
	case "gzip", "gunzip":
		return "gzip"
	case "xz", "unxz":
		return "xz"
	case "zstd", "unzstd":
		return "zstd"
	default:
		return ""
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// queryAllowsRmdir reports whether rmdir can satisfy the request. rmdir only
// removes an already-empty directory, so it must not answer a request to empty
// a directory or remove one with its contents still inside.
func queryAllowsRmdir(query string) bool {
	lower := strings.ToLower(query)
	if strings.Contains(lower, "rmdir") {
		return true
	}
	return !queryEmptiesDirectory(lower) && !queryWantsNonEmptyRemoval(lower)
}

func queryEmptiesDirectory(lower string) bool {
	for _, phrase := range []string{
		"empty a ", "empty the ", "empty this ", "empty that ", "empty my ", "empty your ",
		"clear out ", "clear the contents", "clear a directory", "clear a folder",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return strings.HasPrefix(strings.TrimSpace(lower), "empty ")
}

func queryWantsNonEmptyRemoval(lower string) bool {
	for _, word := range []string{
		"everything", "contents", "content", "non-empty", "nonempty", "recursive",
		"recursively", "force", "with files", "files inside", "all files",
		"all its", "not empty", "entire directory", "whole directory",
	} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// queryRemovesDirectory reports whether the directory itself is the object of
// a removal request, as in "remove a directory and everything in it". It is
// false when the directory is only the location ("delete everything in a
// folder") or when the request is to empty it without removing it.
func queryRemovesDirectory(lower string) bool {
	if queryEmptiesDirectory(lower) || strings.Contains(lower, " empty ") || strings.HasPrefix(strings.TrimSpace(lower), "empty ") {
		return false
	}
	words := wordList(lower)
	verb := -1
	for i, word := range words {
		if actionWordFamily[word] == "remove" {
			verb = i
			break
		}
	}
	if verb < 0 {
		return false
	}
	for i := verb + 1; i < len(words); i++ {
		switch words[i] {
		case "directory", "directories", "folder", "folders", "dir", "dirs":
			// Only determiners and adjectives may separate the verb from its
			// object. "delete a user and their home directory" is about the
			// user, not about removing a directory.
			for _, between := range words[verb+1 : i] {
				if !removeDirectoryQualifiers[between] {
					return false
				}
			}
			return true
		}
	}
	return false
}

var removeDirectoryQualifiers = map[string]bool{
	"a": true, "an": true, "the": true, "this": true, "that": true,
	"my": true, "your": true, "our": true, "their": true, "its": true,
	"whole": true, "entire": true, "all": true, "empty": true,
	"non-empty": true, "recursive": true, "force": true, "with": true,
	"files": true, "contents": true, "content": true, "everything": true,
}

func isRecursiveRemove(command string) bool {
	lower := " " + strings.ToLower(command) + " "
	if firstCommandWord(command) != "rm" {
		return false
	}
	return strings.Contains(lower, " -r ") || strings.Contains(lower, " -r{{") ||
		strings.Contains(lower, " -rf ") || strings.Contains(lower, " -fr ") ||
		strings.Contains(lower, " --recursive ") || strings.Contains(lower, " -r*")
}

// queryClearsDirectoryContents reports whether the request targets the things
// inside a directory rather than the directory itself.
func queryClearsDirectoryContents(lower string) bool {
	hasObject := strings.Contains(lower, "files") || strings.Contains(lower, "contents") ||
		strings.Contains(lower, "everything")
	hasDirectory := strings.Contains(lower, "folder") || strings.Contains(lower, "directory") ||
		strings.Contains(lower, " dir")
	hasLocation := strings.Contains(lower, " in a ") || strings.Contains(lower, " in the ") ||
		strings.Contains(lower, " inside ") || strings.Contains(lower, " of a ") ||
		strings.Contains(lower, " of the ")
	return hasObject && hasDirectory && hasLocation
}

func isEmptyDirectoryCleanup(command string) bool {
	lower := strings.ToLower(command)
	return strings.Contains(lower, "-mindepth 1") && strings.Contains(lower, "-delete")
}

var formatWords = map[string]bool{
	"pdf": true, "docx": true, "xlsx": true, "pptx": true, "odt": true,
	"mp4": true, "mkv": true, "avi": true, "mov": true, "webm": true,
	"mp3": true, "wav": true, "flac": true, "ogg": true, "m4a": true,
	"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true,
	"svg": true, "bmp": true, "tiff": true,
	"zip": true, "tar": true, "gz": true, "bz2": true, "xz": true,
	"zst": true, "7z": true, "rar": true, "iso": true, "dmg": true,
}

func queryMentionsFormat(query string) bool {
	for _, word := range wordList(query) {
		if formatWords[word] {
			return true
		}
	}
	return false
}

func queryMentionsGenericFile(query string) bool {
	for _, word := range wordList(query) {
		if word == "file" || word == "files" {
			return true
		}
	}
	return false
}

func mentionsFormat(view *entryView) bool {
	for word := range formatWords {
		if textContainsWord(view.all, word) {
			return true
		}
	}
	return false
}

// entryAllowed applies request-specific filters to one entry. rmdir is the
// only command that currently needs one: it cannot remove a directory with
// contents, so it must not answer a request that says otherwise.
func entryAllowed(view *entryView, query string) bool {
	return view.firstCommandWord != "rmdir" || queryAllowsRmdir(query)
}
