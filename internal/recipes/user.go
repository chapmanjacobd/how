package recipes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chapmanjacobd/how/internal/index"
)

// ProjectFileName is the recipe file how looks for in a project directory and
// its ancestors. The file is committed with the project, so commands that only
// make sense there travel with the code.
const ProjectFileName = ".how-recipes.json"

// userRecipe is the on-disk shape of a user-provided recipe. Unlike the built-in
// book, a user file is standalone, so each entry may declare its own platform,
// shell, and display-environment constraints.
type userRecipe struct {
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Command       string   `json:"command"`
	Keywords      []string `json:"keywords"`
	Platform      string   `json:"platform,omitempty"`
	Shell         string   `json:"shell,omitempty"`
	DisplayServer string   `json:"display_server,omitempty"`
}

// LoadUserFile loads a standalone recipe file, such as a project's
// .how-recipes.json.
func LoadUserFile(path string) ([]index.Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	recipes, err := decodeArray[userRecipe](data)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	entries := make([]index.Entry, 0, len(recipes))
	for i, recipe := range recipes {
		entry, err := recipe.entry()
		if err != nil {
			return nil, fmt.Errorf("%s recipe %d: %w", path, i, err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (r userRecipe) entry() (index.Entry, error) {
	if r.Title == "" || r.Description == "" || r.Command == "" {
		return index.Entry{}, errors.New("missing a title, description, or command")
	}
	platform := strings.ToLower(strings.TrimSpace(r.Platform))
	if platform == "" {
		platform = "common"
	}
	if !ValidPlatform(platform) {
		return index.Entry{}, fmt.Errorf("unsupported platform %q", r.Platform)
	}
	shell := strings.ToLower(strings.TrimSpace(r.Shell))
	if !ValidShell(shell) {
		return index.Entry{}, fmt.Errorf("unsupported shell %q", r.Shell)
	}
	displayServer := strings.ToLower(strings.TrimSpace(r.DisplayServer))
	if !ValidDisplayServer(displayServer) {
		return index.Entry{}, fmt.Errorf("unsupported display environment %q", r.DisplayServer)
	}
	return index.Entry{
		Title:         r.Title,
		Description:   r.Description,
		Command:       r.Command,
		Platform:      platform,
		Shell:         shell,
		DisplayServer: displayServer,
		Keywords:      r.Keywords,
		Source:        "user recipe",
		Recipe:        true,
	}, nil
}

// FindProjectFile returns the nearest .how-recipes.json at or above start. An
// empty path means no project file was found. The search stops at the
// filesystem root, so a recipe file in a parent project is used from any
// subdirectory but another project does not inherit it.
func FindProjectFile(start string) (string, error) {
	if start == "" {
		start = "."
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		dir = filepath.Dir(dir)
	}

	for {
		path := filepath.Join(dir, ProjectFileName)
		info, err := os.Stat(path)
		switch {
		case err == nil && info.IsDir():
			return "", fmt.Errorf("%s is a directory, want a recipe file", path)
		case err == nil:
			return path, nil
		case errors.Is(err, os.ErrNotExist):
		default:
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}
