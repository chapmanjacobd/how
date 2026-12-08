// Package recipes embeds the curated command reference table that supplements
// the tldr pages.
package recipes

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

//go:embed book/*.json
var files embed.FS

const bookDir = "book"

//go:generate go run ./cmd/cleanrecipes

// Constraints are the platform, shell, and display-server filters declared by
// a recipe file name. An empty field means the file's recipes work everywhere.
type Constraints struct {
	Platform      string
	Shell         string
	DisplayServer string
}

// ParseFilename returns the constraints encoded in a recipe file name.
//
// A file named common.json has no constraints. Otherwise, the name starts with
// one or more field-value segments separated by "--". Values for a single field
// are joined with "+". For example, platform-unix--shell-posix.json declares
// the Unix platform and the POSIX shell, while shell-bash+zsh.json declares
// both the bash and zsh shells. Segments must appear in the order platform,
// shell, display. The recipe entries themselves carry no platform, shell, or
// display-server fields.
func ParseFilename(name string) (Constraints, error) {
	const suffix = ".json"
	if !strings.HasSuffix(name, suffix) {
		return Constraints{}, fmt.Errorf("recipe file %q does not end in %s", name, suffix)
	}
	base := strings.TrimSuffix(name, suffix)
	if base == "common" {
		return Constraints{}, nil
	}
	if base == "" {
		return Constraints{}, fmt.Errorf("recipe file %q has no name", name)
	}

	var constraints Constraints
	seen := make(map[string]bool)
	lastField := ""
	for _, segment := range strings.Split(base, "--") {
		field, value, ok := strings.Cut(segment, "-")
		if !ok || field == "" || value == "" {
			return Constraints{}, fmt.Errorf("recipe file %q has invalid segment %q", name, segment)
		}
		if seen[field] {
			return Constraints{}, fmt.Errorf("recipe file %q declares %s more than once", name, field)
		}
		seen[field] = true
		if lastField != "" && fieldRank(field) < fieldRank(lastField) {
			return Constraints{}, fmt.Errorf("recipe file %q declares %s after %s; use platform, shell, display order",
				name, field, lastField)
		}
		lastField = field

		if strings.Contains(value, ",") {
			return Constraints{}, fmt.Errorf("recipe file %q joins multiple %s values with +, not ,", name, field)
		}
		value = strings.ToLower(strings.ReplaceAll(value, "+", ","))
		switch field {
		case "platform":
			if !ValidPlatform(value) {
				return Constraints{}, fmt.Errorf("recipe file %q has unsupported platform %q", name, value)
			}
			constraints.Platform = value
		case "shell":
			if !ValidShell(value) {
				return Constraints{}, fmt.Errorf("recipe file %q has unsupported shell %q", name, value)
			}
			constraints.Shell = value
		case "display":
			if !ValidDisplayServer(value) {
				return Constraints{}, fmt.Errorf("recipe file %q has unsupported display environment %q", name, value)
			}
			constraints.DisplayServer = value
		default:
			return Constraints{}, fmt.Errorf("recipe file %q has unknown field %q", name, field)
		}
	}
	return constraints, nil
}

func fieldRank(field string) int {
	switch field {
	case "platform":
		return 0
	case "shell":
		return 1
	case "display":
		return 2
	default:
		return -1
	}
}

// String describes the constraints for error messages.
func (c Constraints) String() string {
	var parts []string
	if c.Platform != "" {
		parts = append(parts, "platform="+c.Platform)
	}
	if c.Shell != "" {
		parts = append(parts, "shell="+c.Shell)
	}
	if c.DisplayServer != "" {
		parts = append(parts, "display="+c.DisplayServer)
	}
	if len(parts) == 0 {
		return "common"
	}
	return strings.Join(parts, ", ")
}

// Fingerprint identifies the embedded recipe book. It is part of the index
// cache name so upgrading how rebuilds an index that was built from older
// recipes, even when the downloaded snapshots have not changed.
func Fingerprint() string {
	return fingerprint
}

var fingerprint = func() string {
	dir, err := files.ReadDir(bookDir)
	if err != nil {
		return "unknown"
	}
	hash := sha256.New()
	for _, file := range dir {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		data, err := files.ReadFile(bookDir + "/" + file.Name())
		if err != nil {
			return "unknown"
		}
		hash.Write([]byte(file.Name()))
		hash.Write([]byte{0})
		hash.Write(data)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)[:8])
}()

// recipeEntry is the on-disk shape of one recipe. The environment constraints
// live in the file name, so they are intentionally absent here.
type recipeEntry struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Command     string   `json:"command"`
	Keywords    []string `json:"keywords"`
}

// Load returns the built-in recipes.
func Load() ([]index.Entry, error) {
	dir, err := files.ReadDir(bookDir)
	if err != nil {
		return nil, err
	}
	var entries []index.Entry
	seen := make(map[Constraints]string)
	for _, file := range dir {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		constraints, err := ParseFilename(file.Name())
		if err != nil {
			return nil, err
		}
		if previous, ok := seen[constraints]; ok {
			return nil, fmt.Errorf("recipe files %s and %s declare the same constraints (%s)",
				previous, file.Name(), constraints)
		}
		seen[constraints] = file.Name()

		data, err := files.ReadFile(bookDir + "/" + file.Name())
		if err != nil {
			return nil, err
		}
		recipes, err := decodeRecipes(data)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file.Name(), err)
		}
		platform := constraints.Platform
		if platform == "" {
			platform = "common"
		}
		for i, recipe := range recipes {
			if recipe.Title == "" || recipe.Description == "" || recipe.Command == "" {
				return nil, fmt.Errorf("recipe %s entry %d is missing a title, description, or command",
					file.Name(), i)
			}
			entries = append(entries, index.Entry{
				Title:         recipe.Title,
				Description:   recipe.Description,
				Command:       recipe.Command,
				Platform:      platform,
				Shell:         constraints.Shell,
				DisplayServer: constraints.DisplayServer,
				Keywords:      recipe.Keywords,
				Source:        "how recipe book",
				Recipe:        true,
			})
		}
	}
	return entries, nil
}

func decodeRecipes(data []byte) ([]recipeEntry, error) {
	return decodeArray[recipeEntry](data)
}

func decodeArray[T any](data []byte) ([]T, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var entries []T
	if err := dec.Decode(&entries); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("trailing data after recipe array")
	}
	return entries, nil
}

// ValidShell reports whether value is a supported recipe shell or a
// comma-separated combination of supported shells.
func ValidShell(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "common", "posix", "bash", "zsh", "fish", "nushell", "elvish", "xonsh", "murex", "powershell", "cmd":
		default:
			return false
		}
	}
	return true
}

// ValidPlatform reports whether value is a supported recipe platform or a
// comma-separated combination of platforms. "unix" covers Linux, macOS, and
// the BSDs without naming each one.
func ValidPlatform(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "common", "unix", "linux", "osx", "windows", "android", "freebsd", "netbsd", "openbsd", "sunos":
		default:
			return false
		}
	}
	return true
}

// ValidDisplayServer reports whether value is a supported display environment
// or a comma-separated combination of supported display environments.
func ValidDisplayServer(value string) bool {
	if value == "" {
		return true
	}
	for _, part := range strings.Split(value, ",") {
		switch strings.ToLower(strings.TrimSpace(part)) {
		case "common", "x11", "wayland":
		default:
			return false
		}
	}
	return true
}
