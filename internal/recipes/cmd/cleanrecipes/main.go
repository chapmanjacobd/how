// Command cleanrecipes normalizes the embedded recipe book.
//
// It trims whitespace, removes empty, duplicate, option-derived, possessive,
// and title-repeating keywords while preserving order, drops byte-for-byte
// duplicate entries, and rewrites each recipe file in the project's formatting
// style. A recipe file's name declares its platform, shell, and display-server
// constraints. Use -check in CI to fail when cleanup is needed without
// modifying files.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/chapmanjacobd/how/internal/recipes"
)

type entry struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Command     string   `json:"command"`
	Keywords    []string `json:"keywords"`
}

type removedKeyword struct {
	file    string
	entry   string
	keyword string
}

type report struct {
	entries               []entry
	removedKeywords       []removedKeyword
	duplicateEntries      int
	duplicateCommands     []string
	duplicateDescriptions []string
}

type fileInput struct {
	name    string
	path    string
	data    []byte
	entries []entry
	cleaned []byte
}

func main() {
	dir := flag.String("dir", "", "directory containing recipe JSON files")
	check := flag.Bool("check", false, "report whether cleanup is needed without writing")
	verbose := flag.Bool("v", false, "print each removed keyword")
	duplicates := flag.Bool("duplicates", false, "print duplicate commands and descriptions")
	flag.Parse()

	resolved, err := resolveDir(*dir)
	if err != nil {
		fail(err)
	}
	inputs, err := readDir(resolved)
	if err != nil {
		fail(err)
	}

	totalEntries := 0
	totalRemoved := 0
	totalDuplicateEntries := 0
	changed := 0
	for i := range inputs {
		result := clean(inputs[i].name, inputs[i].entries)
		inputs[i].cleaned = format(result.entries)
		if !bytes.Equal(inputs[i].data, inputs[i].cleaned) {
			changed++
		}
		totalEntries += len(result.entries)
		totalRemoved += len(result.removedKeywords)
		totalDuplicateEntries += result.duplicateEntries

		if *verbose {
			for _, removed := range result.removedKeywords {
				keyword := removed.keyword
				if keyword == "" {
					keyword = "(blank)"
				}
				fmt.Fprintf(os.Stderr, "removed keyword %q from %q in %s\n",
					keyword, removed.entry, removed.file)
			}
		}
		if *duplicates {
			for _, command := range result.duplicateCommands {
				fmt.Fprintf(os.Stderr, "duplicate command in %s: %s\n", inputs[i].name, command)
			}
			for _, description := range result.duplicateDescriptions {
				fmt.Fprintf(os.Stderr, "duplicate description in %s: %s\n", inputs[i].name, description)
			}
		}
	}

	if *check {
		if changed > 0 {
			fmt.Fprintf(os.Stderr, "%s needs cleanup (%d recipes across %d files, %d duplicate/blank keywords, %d duplicate entries)\n",
				resolved, totalEntries, len(inputs), totalRemoved, totalDuplicateEntries)
			for _, input := range inputs {
				if !bytes.Equal(input.data, input.cleaned) {
					fmt.Fprintf(os.Stderr, "  %s\n", input.path)
				}
			}
			os.Exit(1)
		}
		fmt.Printf("%s is clean (%d recipes across %d files)\n", resolved, totalEntries, len(inputs))
		return
	}

	if changed == 0 {
		fmt.Printf("%s is clean (%d recipes across %d files)\n", resolved, totalEntries, len(inputs))
		return
	}
	for _, input := range inputs {
		if bytes.Equal(input.data, input.cleaned) {
			continue
		}
		if err := write(input.path, input.cleaned); err != nil {
			fail(err)
		}
	}
	fmt.Printf("cleaned %s: %d recipes across %d files, removed %d duplicate/blank keywords and %d duplicate entries\n",
		resolved, totalEntries, len(inputs), totalRemoved, totalDuplicateEntries)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "cleanrecipes: %v\n", err)
	os.Exit(1)
}

func resolveDir(dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}
	for _, candidate := range []string{
		filepath.Join("internal", "recipes", "book"),
		"book",
	} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("recipe directory not found; use -dir")
}

func readDir(dir string) ([]fileInput, error) {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var inputs []fileInput
	seen := make(map[recipes.Constraints]string)
	for _, dirEntry := range dirEntries {
		if dirEntry.IsDir() || !strings.HasSuffix(dirEntry.Name(), ".json") {
			continue
		}
		constraints, err := recipes.ParseFilename(dirEntry.Name())
		if err != nil {
			return nil, err
		}
		if previous, ok := seen[constraints]; ok {
			return nil, fmt.Errorf("%s and %s declare the same constraints (%s)",
				previous, dirEntry.Name(), constraints)
		}
		seen[constraints] = dirEntry.Name()

		path := filepath.Join(dir, dirEntry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		entries, err := decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if err := validate(entries); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		inputs = append(inputs, fileInput{
			name:    dirEntry.Name(),
			path:    path,
			data:    data,
			entries: entries,
		})
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("no recipe JSON files in %s", dir)
	}
	return inputs, nil
}

func decode(data []byte) ([]entry, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var entries []entry
	if err := dec.Decode(&entries); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errors.New("trailing data after recipe array")
	}
	return entries, nil
}

func validate(entries []entry) error {
	for i, entry := range entries {
		if entry.Title == "" || entry.Description == "" || entry.Command == "" {
			return fmt.Errorf("recipe %d is missing a title, description, or command", i)
		}
	}
	return nil
}

func clean(file string, entries []entry) report {
	result := report{entries: make([]entry, 0, len(entries))}
	seenEntries := make(map[string]bool, len(entries))
	commandCounts := make(map[string]int, len(entries))
	descriptionCounts := make(map[string]int, len(entries))

	for _, current := range entries {
		current.Title = strings.TrimSpace(current.Title)
		current.Description = strings.TrimSpace(current.Description)
		current.Command = strings.TrimSpace(current.Command)
		keywords, removed := cleanKeywords(current.Title, current.Description, current.Command, current.Keywords)
		current.Keywords = keywords
		for _, keyword := range removed {
			result.removedKeywords = append(result.removedKeywords, removedKeyword{
				file:    file,
				entry:   current.Description,
				keyword: keyword,
			})
		}

		key := entryKey(current)
		if seenEntries[key] {
			result.duplicateEntries++
			continue
		}
		seenEntries[key] = true
		result.entries = append(result.entries, current)
		commandCounts[current.Command]++
		descriptionCounts[current.Description]++
	}

	result.duplicateCommands = repeatedKeys(commandCounts)
	result.duplicateDescriptions = repeatedKeys(descriptionCounts)
	return result
}

// cleanKeywords removes keyword noise. Multiword keywords are split because
// search indexes individual terms, not phrases. An option name, such as -o or
// --untracked-files=no, only repeats the command text, a possessive form such
// as "jq's" should be its base word, and a keyword already covered by the
// description is redundant. Blank, duplicate, and punctuation-only keywords
// are dropped as well.
func cleanKeywords(title, description, command string, keywords []string) ([]string, []string) {
	title = strings.ToLower(strings.TrimSpace(title))
	flagBodies := optionBodies(command)
	descriptionWords := wordSet(description)
	out := make([]string, 0, len(keywords))
	seen := make(map[string]bool, len(keywords))
	var removed []string
	for _, rawKeyword := range keywords {
		parts := strings.Fields(strings.Join(strings.Fields(rawKeyword), " "))
		if len(parts) == 0 {
			removed = append(removed, "")
			continue
		}
		for _, keyword := range parts {
			if redundantKeyword(keyword, title, flagBodies) {
				removed = append(removed, keyword)
				continue
			}
			base := strings.TrimSuffix(strings.TrimSuffix(keyword, "'s"), "'")
			if base != keyword && strings.EqualFold(strings.TrimSpace(base), title) {
				removed = append(removed, keyword)
				continue
			}
			keyword = base
			if keyword == "" || redundantKeyword(keyword, title, flagBodies) {
				removed = append(removed, keyword)
				continue
			}
			if descriptionWords[strings.ToLower(keyword)] {
				removed = append(removed, keyword)
				continue
			}
			key := strings.ToLower(keyword)
			if seen[key] {
				removed = append(removed, keyword)
				continue
			}
			seen[key] = true
			out = append(out, keyword)
		}
	}
	return out, removed
}

func wordSet(text string) map[string]bool {
	words := make(map[string]bool)
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		words[word] = true
	}
	return words
}

// redundantKeyword reports whether a keyword only restates the title, an
// option name, or option punctuation from the command. The title already
// carries the tool or category name at a higher index weight.
func redundantKeyword(keyword, title string, flagBodies map[string]bool) bool {
	lower := strings.ToLower(keyword)
	if lower == title {
		return true
	}
	if strings.HasPrefix(keyword, "-") || strings.HasSuffix(keyword, "=") {
		return true
	}
	if !strings.ContainsAny(keyword, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") {
		return true
	}
	return flagBodies[lower]
}

// optionBodies collects the text after the leading dashes of every option in
// command. Keywords such as "RX" or "Qmq" are bare fragments of -RX and -Qmq
// and add nothing beyond the command text.
func optionBodies(command string) map[string]bool {
	bodies := make(map[string]bool)
	for _, field := range strings.Fields(command) {
		if !strings.HasPrefix(field, "-") || field == "-" {
			continue
		}
		body := strings.TrimLeft(field, "-")
		body = strings.TrimRight(body, `'"`)
		if body == "" {
			continue
		}
		bodies[strings.ToLower(body)] = true
	}
	return bodies
}

func entryKey(entry entry) string {
	return strings.Join([]string{
		entry.Title,
		entry.Description,
		entry.Command,
		strings.Join(entry.Keywords, "\x1f"),
	}, "\x1e")
}

func repeatedKeys(counts map[string]int) []string {
	var repeated []string
	for key, count := range counts {
		if count > 1 {
			repeated = append(repeated, key)
		}
	}
	sort.Strings(repeated)
	return repeated
}

func write(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".recipes-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func format(entries []entry) []byte {
	var b strings.Builder
	b.WriteString("[\n")
	for i, current := range entries {
		if i > 0 {
			b.WriteString(",\n")
		}
		b.WriteString("  {\n")
		b.WriteString("    \"title\": ")
		b.WriteString(jsonString(current.Title))
		b.WriteString(",\n    \"description\": ")
		b.WriteString(jsonString(current.Description))
		b.WriteString(",\n    \"command\": ")
		b.WriteString(jsonString(current.Command))
		b.WriteString(",\n")
		b.WriteString("    \"keywords\": ")
		b.WriteString(formatKeywords(current.Keywords))
		b.WriteString("\n  }")
	}
	b.WriteString("\n]\n")
	return []byte(b.String())
}

func jsonString(value string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
	return strings.TrimSuffix(b.String(), "\n")
}

// formatKeywords renders one keyword per line so recipe diffs stay readable.
// An empty list stays on one line.
func formatKeywords(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteString("[\n")
	for i, value := range values {
		if i > 0 {
			b.WriteString(",\n")
		}
		b.WriteString("      ")
		b.WriteString(jsonString(value))
	}
	b.WriteString("\n    ]")
	return b.String()
}
