// Package tldr parses tldr-pages markdown into command reference entries.
package tldr

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

// EntriesFromArchive reads a tldr source archive (tar.gz) and returns entries
// for the requested platforms.
func EntriesFromArchive(r io.Reader, platforms []string) (entries []index.Entry, err error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := gz.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	allowed := platformSet(platforms)
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		platform, file, ok := pagePath(hdr.Name)
		if !ok || !allowed[platform] {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, 2<<20))
		if err != nil {
			return nil, err
		}
		entries = append(entries, parsePage(platform, file, string(data))...)
	}
	return entries, nil
}

// EntriesFromDir reads a checked-out tldr repository or a pages directory.
func EntriesFromDir(root string, platforms []string) ([]index.Entry, error) {
	pagesDir := root
	if _, err := os.Stat(filepath.Join(root, "pages")); err == nil {
		pagesDir = filepath.Join(root, "pages")
	}
	info, err := os.Stat(pagesDir)
	if err != nil {
		return nil, fmt.Errorf("tldr pages: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("tldr pages %s is not a directory", pagesDir)
	}

	allowed := platformSet(platforms)
	var entries []index.Entry
	for platform := range allowed {
		dir := filepath.Join(pagesDir, platform)
		files, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".md") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, file.Name()))
			if err != nil {
				return nil, err
			}
			entries = append(entries, parsePage(platform, file.Name(), string(data))...)
		}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no tldr pages found under %s", pagesDir)
	}
	return entries, nil
}

func platformSet(platforms []string) map[string]bool {
	if len(platforms) == 0 {
		platforms = []string{"common"}
	}
	set := make(map[string]bool, len(platforms))
	for _, p := range platforms {
		if p != "" && p != "auto" {
			set[p] = true
		}
	}
	if len(set) == 0 {
		set["common"] = true
	}
	return set
}

func pagePath(name string) (platform, file string, ok bool) {
	parts := strings.Split(strings.TrimPrefix(name, "./"), "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] != "pages" {
			continue
		}
		platform = parts[i+1]
		file = parts[i+2]
		if platform == "" || file == "" || !strings.HasSuffix(file, ".md") || i+3 != len(parts) {
			return "", "", false
		}
		return platform, file, true
	}
	return "", "", false
}

var (
	emphasisRE  = regexp.MustCompile(`\[([A-Za-z])\]`)
	printInfoRE = regexp.MustCompile(`(?i)^print (.+\b(information|metadata|details|properties|status)\b.*)$`)
)

// cleanDescription removes tldr's single-letter emphasis markers, so
// "[c]reate a [f]ile" is indexed as "create a file" rather than split into
// "c reate f ile" tokens.
func cleanDescription(text string) string {
	return emphasisRE.ReplaceAllString(text, "$1")
}

// displayDescription rewrites tldr's "Print ... information" phrasing to
// "Show ...", because those commands display metadata rather than send a file
// to a printer. The original verb is kept as a keyword so a request that says
// "print" still finds the command.
func displayDescription(text string) (string, []string) {
	match := printInfoRE.FindStringSubmatch(text)
	if match == nil {
		return text, nil
	}
	return "Show " + match[1], []string{"print"}
}

func parsePage(platform, file, content string) []index.Entry {
	lines := splitLines(content)
	var title string
	source := "https://github.com/tldr-pages/tldr/blob/main/pages/" + platform + "/" + file

	for _, line := range lines {
		if strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(line[2:])
			break
		}
	}
	if title == "" {
		return nil
	}

	var entries []index.Entry
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		description := cleanDescription(strings.TrimSpace(line[2:]))
		if description == "" {
			continue
		}
		description, keywords := displayDescription(description)
		command, next := readCommand(lines, i+1)
		if command == "" {
			continue
		}
		entries = append(entries, index.Entry{
			Title:       title,
			Description: description,
			Command:     command,
			Platform:    platform,
			Source:      source,
			Keywords:    keywords,
		})
		i = next - 1
	}
	return entries
}

func readCommand(lines []string, start int) (string, int) {
	i := start
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "`") {
		return "", start
	}

	var parts []string
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		// Continuation lines in older tldr pages end with a shell newline
		// escape. The displayed command is one line, so drop the backslash.
		line = strings.TrimSuffix(line, `\`)
		parts = append(parts, line)
		i++
		if strings.HasSuffix(line, "`") {
			break
		}
	}
	command := strings.Join(parts, " ")
	command = strings.TrimPrefix(command, "`")
	command = strings.TrimSuffix(command, "`")
	command = strings.Join(strings.Fields(command), " ")
	return command, i
}

func splitLines(content string) []string {
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}
