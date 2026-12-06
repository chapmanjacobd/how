// Package cheat parses cheat/cheatsheets plain-text sheets into command
// reference entries.
package cheat

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

// EntriesFromArchive reads a cheat/cheatsheets source archive (tar.gz) and
// returns entries for every sheet in it.
func EntriesFromArchive(r io.Reader) (entries []index.Entry, err error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := gz.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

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
		rel, ok := archivePath(hdr.Name)
		if !ok {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, 2<<20))
		if err != nil {
			return nil, err
		}
		entries = append(entries, parseSheet(rel, string(data))...)
	}
	return entries, nil
}

// EntriesFromDir reads a checked-out cheat/cheatsheets repository.
func EntriesFromDir(root string) ([]index.Entry, error) {
	var entries []index.Entry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		entries = append(entries, parseSheet(filepath.ToSlash(rel), string(data))...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// archivePath turns an archive member name into a repository-relative sheet
// path, dropping the archive root and hidden metadata files.
func archivePath(name string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(name, "./"), "/")
	if len(parts) < 2 {
		return "", false
	}
	for _, part := range parts[:len(parts)-1] {
		if part == "" || strings.HasPrefix(part, ".") {
			return "", false
		}
	}
	if strings.HasPrefix(parts[len(parts)-1], ".") {
		return "", false
	}
	return strings.Join(parts[1:], "/"), true
}

// parseSheet extracts comments as descriptions and the lines below them as
// commands. Cheat sheets are free-form: a `#` line describes every command
// that follows it until the next description.
func parseSheet(path, content string) []index.Entry {
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if title == "" {
		return nil
	}
	keywords := frontmatterTags(content)
	source := "https://github.com/cheat/cheatsheets/blob/master/" + path

	var entries []index.Entry
	var description []string
	lastCommand := -1 // index into entries for continuation lines
	commandsSeen := false
	for _, line := range splitLines(content) {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			continue
		case strings.HasPrefix(trimmed, "#"):
			if commandsSeen {
				description = nil
				commandsSeen = false
			}
			text := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if text == "" {
				continue
			}
			description = append(description, text)
			lastCommand = -1
		case len(description) == 0:
			// Prose before the first description has no command meaning.
			continue
		default:
			command := normalizePlaceholders(strings.Join(strings.Fields(trimmed), " "))
			if command == "" {
				continue
			}
			if startsIndented(line) && lastCommand >= 0 {
				entries[lastCommand].Command += " " + command
				continue
			}
			if !looksLikeCommand(command) {
				continue
			}
			entries = append(entries, index.Entry{
				Title:       title,
				Description: strings.Join(description, " "),
				Command:     command,
				Platform:    "common",
				Source:      source,
				Keywords:    keywords,
			})
			lastCommand = len(entries) - 1
			commandsSeen = true
		}
	}
	return entries
}

func startsIndented(line string) bool {
	return line != "" && (line[0] == ' ' || line[0] == '\t')
}

// anglePlaceholderRE matches cheat's <value> placeholder syntax without
// consuming shell redirections such as `< file` or `cmd <in >out`.
var anglePlaceholderRE = regexp.MustCompile(`<([^<>\s](?:[^<>]*[^<>\s])?)>`)

// normalizePlaceholders rewrites cheat's <value> placeholders to the
// {{value}} form used by the reference table, so filling and composition work
// for both sources.
func normalizePlaceholders(command string) string {
	return anglePlaceholderRE.ReplaceAllString(command, "{{$1}}")
}

// looksLikeCommand filters sheet lines that are documentation markup rather
// than shell commands, such as Markdown list items and AsciiDoc attributes.
func looksLikeCommand(command string) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	first := fields[0]
	switch first[0] {
	case '-', '*', '+', '>', '|', '`':
		return false
	}
	if strings.Trim(first, "-=_") == "" {
		return false
	}
	if strings.HasPrefix(first, ".") && !strings.HasPrefix(first, "./") && !strings.HasPrefix(first, "../") {
		return false
	}
	return true
}

func frontmatterTags(content string) []string {
	lines := splitLines(content)
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "---" {
			return nil
		}
		if !strings.HasPrefix(line, "tags:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "tags:"))
		value = strings.TrimPrefix(value, "[")
		value = strings.TrimSuffix(value, "]")
		var tags []string
		for _, tag := range strings.Split(value, ",") {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				tags = append(tags, tag)
			}
		}
		return tags
	}
	return nil
}

func splitLines(content string) []string {
	var lines []string
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 64*1024), 512*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines
}

// ValidateSheet checks whether file looks like a cheat sheet with at least
// one described command. It is used by the test suite.
func ValidateSheet(content string) error {
	if len(parseSheet("sheet", content)) == 0 {
		return fmt.Errorf("missing described command")
	}
	return nil
}
