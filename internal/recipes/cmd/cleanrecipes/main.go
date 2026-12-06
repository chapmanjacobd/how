// Command cleanrecipes normalizes the embedded recipe book.
//
// It trims whitespace, removes empty and duplicate keywords while preserving
// order, drops byte-for-byte duplicate entries, and rewrites recipes.json in
// the project's formatting style. Use -check in CI to fail when cleanup is
// needed without modifying the file.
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

	"github.com/chapmanjacobd/how/internal/recipes"
)

type entry struct {
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Command       string   `json:"command"`
	Platform      string   `json:"platform,omitempty"`
	Shell         string   `json:"shell,omitempty"`
	DisplayServer string   `json:"display_server,omitempty"`
	Keywords      []string `json:"keywords"`
}

type removedKeyword struct {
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

func main() {
	path := flag.String("path", "", "path to recipes.json")
	check := flag.Bool("check", false, "report whether cleanup is needed without writing")
	verbose := flag.Bool("v", false, "print each removed keyword")
	duplicates := flag.Bool("duplicates", false, "print duplicate commands and descriptions")
	flag.Parse()

	resolved, err := resolvePath(*path)
	if err != nil {
		fail(err)
	}
	original, err := os.ReadFile(resolved)
	if err != nil {
		fail(err)
	}
	parsed, err := decode(original)
	if err != nil {
		fail(fmt.Errorf("%s: %w", resolved, err))
	}
	if err := validate(parsed); err != nil {
		fail(fmt.Errorf("%s: %w", resolved, err))
	}

	result := clean(parsed)
	data := format(result.entries)
	changed := !bytes.Equal(original, data)

	if *verbose {
		for _, removed := range result.removedKeywords {
			keyword := removed.keyword
			if keyword == "" {
				keyword = "(blank)"
			}
			fmt.Fprintf(os.Stderr, "removed keyword %q from %q\n", keyword, removed.entry)
		}
	}
	if *duplicates {
		for _, command := range result.duplicateCommands {
			fmt.Fprintf(os.Stderr, "duplicate command: %s\n", command)
		}
		for _, description := range result.duplicateDescriptions {
			fmt.Fprintf(os.Stderr, "duplicate description: %s\n", description)
		}
	}

	if *check {
		if changed {
			fmt.Fprintf(os.Stderr, "%s needs cleanup (%d recipes, %d duplicate/blank keywords, %d duplicate entries)\n",
				resolved, len(result.entries), len(result.removedKeywords), result.duplicateEntries)
			os.Exit(1)
		}
		fmt.Printf("%s is clean (%d recipes)\n", resolved, len(result.entries))
		return
	}

	if !changed {
		fmt.Printf("%s is clean (%d recipes)\n", resolved, len(result.entries))
		return
	}
	if err := write(resolved, data); err != nil {
		fail(err)
	}
	fmt.Printf("cleaned %s: %d recipes, removed %d duplicate/blank keywords and %d duplicate entries\n",
		resolved, len(result.entries), len(result.removedKeywords), result.duplicateEntries)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "cleanrecipes: %v\n", err)
	os.Exit(1)
}

func resolvePath(path string) (string, error) {
	if path != "" {
		return path, nil
	}
	for _, candidate := range []string{
		"recipes.json",
		filepath.Join("internal", "recipes", "recipes.json"),
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", errors.New("recipes.json not found; use -path")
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
		if !recipes.ValidShell(entry.Shell) {
			return fmt.Errorf("recipe %d has unsupported shell %q", i, entry.Shell)
		}
		if !recipes.ValidPlatform(entry.Platform) {
			return fmt.Errorf("recipe %d has unsupported platform %q", i, entry.Platform)
		}
		if !recipes.ValidDisplayServer(entry.DisplayServer) {
			return fmt.Errorf("recipe %d has unsupported display server %q", i, entry.DisplayServer)
		}
	}
	return nil
}

func clean(entries []entry) report {
	result := report{entries: make([]entry, 0, len(entries))}
	seenEntries := make(map[string]bool, len(entries))
	commandCounts := make(map[string]int, len(entries))
	descriptionCounts := make(map[string]int, len(entries))

	for _, current := range entries {
		keywords, removed := cleanKeywords(current.Keywords)
		current.Title = strings.TrimSpace(current.Title)
		current.Description = strings.TrimSpace(current.Description)
		current.Command = strings.TrimSpace(current.Command)
		current.Platform = strings.TrimSpace(current.Platform)
		current.Shell = strings.TrimSpace(current.Shell)
		current.DisplayServer = strings.TrimSpace(current.DisplayServer)
		current.Keywords = keywords
		for _, keyword := range removed {
			result.removedKeywords = append(result.removedKeywords, removedKeyword{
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

func cleanKeywords(keywords []string) ([]string, []string) {
	out := make([]string, 0, len(keywords))
	seen := make(map[string]bool, len(keywords))
	var removed []string
	for _, keyword := range keywords {
		keyword = strings.Join(strings.Fields(keyword), " ")
		if keyword == "" {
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
	return out, removed
}

func entryKey(entry entry) string {
	return strings.Join([]string{
		entry.Title,
		entry.Description,
		entry.Command,
		entry.Platform,
		entry.Shell,
		entry.DisplayServer,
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
		if current.Platform != "" {
			b.WriteString("    \"platform\": ")
			b.WriteString(jsonString(current.Platform))
			b.WriteString(",\n")
		}
		if current.Shell != "" {
			b.WriteString("    \"shell\": ")
			b.WriteString(jsonString(current.Shell))
			b.WriteString(",\n")
		}
		if current.DisplayServer != "" {
			b.WriteString("    \"display_server\": ")
			b.WriteString(jsonString(current.DisplayServer))
			b.WriteString(",\n")
		}
		b.WriteString("    \"keywords\": ")
		b.WriteString(jsonStrings(current.Keywords))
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

func jsonStrings(values []string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, value := range values {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(jsonString(value))
	}
	b.WriteByte(']')
	return b.String()
}
