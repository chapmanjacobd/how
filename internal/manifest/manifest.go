// Package manifest pins the model files and tldr snapshot that how downloads.
package manifest

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/chapmanjacobd/how/internal/fetch"
)

// Model describes one downloadable Model2Vec static embedding model.
type Model struct {
	Name        string
	Repo        string
	Revision    string
	Description string
	Files       []fetch.File
}

// Models is the built-in model registry.
var Models = map[string]Model{
	"potion-base-8M": {
		Name:        "potion-base-8M",
		Repo:        "minishlab/potion-base-8M",
		Revision:    "bf8b056651a2c21b8d2565580b8569da283cab23",
		Description: "8M parameters, 256 dimensions, about 30 MB. The default.",
		Files: []fetch.File{
			{
				Name:   "model.safetensors",
				URL:    "https://huggingface.co/minishlab/potion-base-8M/resolve/bf8b056651a2c21b8d2565580b8569da283cab23/model.safetensors",
				SHA256: "f65d0f325faadc1e121c319e2faa41170d3fa07d8c89abd48ca5358d9a223de2",
				Size:   30236760,
			},
			{
				Name:   "tokenizer.json",
				URL:    "https://huggingface.co/minishlab/potion-base-8M/resolve/bf8b056651a2c21b8d2565580b8569da283cab23/tokenizer.json",
				SHA256: "e67e803f624fb4d67dea1c730d06e1067e1b14d830e2c2202569e3ef0f70bb50",
				Size:   683666,
			},
			{
				Name:   "config.json",
				URL:    "https://huggingface.co/minishlab/potion-base-8M/resolve/bf8b056651a2c21b8d2565580b8569da283cab23/config.json",
				SHA256: "2a6ac0e9aaa356a68a5688070db78fc3a464fefe85d2f06a1905ce3718687553",
				Size:   202,
			},
		},
	},
	"potion-retrieval-32M": {
		Name:        "potion-retrieval-32M",
		Repo:        "minishlab/potion-retrieval-32M",
		Revision:    "6fc8051fab2a1e0ee76689cf08c853792ac285e7",
		Description: "32M parameters, 512 dimensions, about 130 MB. Better retrieval, slower first download.",
		Files: []fetch.File{
			{
				Name:   "model.safetensors",
				URL:    "https://huggingface.co/minishlab/potion-retrieval-32M/resolve/6fc8051fab2a1e0ee76689cf08c853792ac285e7/model.safetensors",
				SHA256: "07609e5bd33aad37900b3fd62f4ec96f6daec88ca4d46b9d8b928bfababf6ea0",
				Size:   129210456,
			},
			{
				Name:   "tokenizer.json",
				URL:    "https://huggingface.co/minishlab/potion-retrieval-32M/resolve/6fc8051fab2a1e0ee76689cf08c853792ac285e7/tokenizer.json",
				SHA256: "7d75cbc54318138807c401b0f0c9721117c628b39de8e8e0edb6cb17e0ee7d18",
				Size:   1493150,
			},
			{
				Name:   "config.json",
				URL:    "https://huggingface.co/minishlab/potion-retrieval-32M/resolve/6fc8051fab2a1e0ee76689cf08c853792ac285e7/config.json",
				SHA256: "63c00d90824c832c04ec1d02b6a983fb90489bf049f29fbff15ba481b8a432ee",
				Size:   202,
			},
		},
	},
}

// ModelByName returns a built-in model.
func ModelByName(name string) (Model, bool) {
	m, ok := Models[name]
	return m, ok
}

// Snapshot is a pinned source archive used to build the reference table.
type Snapshot struct {
	Revision string
	URL      string
	SHA256   string
	Size     int64
}

// TldrSnapshot is the current pinned tldr-pages source archive.
var TldrSnapshot = Snapshot{
	Revision: "2321691b0b179dbc21097c79a0a664e88e8c79e5",
	URL:      "https://codeload.github.com/tldr-pages/tldr/tar.gz/2321691b0b179dbc21097c79a0a664e88e8c79e5",
	SHA256:   "446dfa36105f76356d173523558a433696a67828e19e1aafa2431944c63cea8e",
	Size:     7116641,
}

// CheatSnapshot is the current pinned cheat/cheatsheets source archive.
var CheatSnapshot = Snapshot{
	Revision: "36bdb99dcfadde210503d8c2dcf94b34ee950e1d",
	URL:      "https://codeload.github.com/cheat/cheatsheets/tar.gz/36bdb99dcfadde210503d8c2dcf94b34ee950e1d",
	SHA256:   "172a3fc8c78056798485344ad501005c2d47b11e1b022b7f099942c453cfa451",
	Size:     98865,
}

// Platforms returns the tldr page directories for the current system.
func Platforms() []string {
	platform := OSPlatform(runtime.GOOS)
	if platform == "common" {
		return []string{"common"}
	}
	return []string{"common", platform}
}

// OSPlatform maps a GOOS value to a tldr platform directory.
func OSPlatform(goos string) string {
	switch goos {
	case "darwin":
		return "osx"
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	case "freebsd":
		return "freebsd"
	case "netbsd":
		return "netbsd"
	case "openbsd":
		return "openbsd"
	case "solaris", "illumos":
		return "sunos"
	default:
		return "common"
	}
}

// AllPlatforms returns every platform directory that how indexes. The index
// is shared across platforms so changing the platform setting does not force
// a rebuild.
func AllPlatforms() []string {
	return []string{"common", "linux", "osx", "windows", "android", "freebsd", "netbsd", "openbsd", "sunos"}
}

// PlatformsFor returns common plus a specific platform.
func PlatformsFor(platform string) []string {
	platform = strings.TrimSpace(platform)
	if platform == "" || platform == "auto" {
		return Platforms()
	}
	if platform == "common" {
		return []string{"common"}
	}
	return []string{"common", platform}
}

// IndexName returns the cache key for a reference index built with model.
// Both source revisions are part of the name, so updating either snapshot
// builds a fresh index instead of reusing a stale one.
func IndexName(model string) string {
	return fmt.Sprintf("reference-%s-%s-%s",
		shortRevision(TldrSnapshot.Revision),
		shortRevision(CheatSnapshot.Revision),
		sanitize(model))
}

func shortRevision(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

func sanitize(value string) string {
	replacer := strings.NewReplacer("/", "-", "\\", "-", " ", "-", "..", "-")
	return replacer.Replace(value)
}
