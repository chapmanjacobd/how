// Package manifest pins the model files and tldr snapshot that how downloads.
package manifest

import (
	"fmt"
	"strings"

	"github.com/chapmanjacobd/how/internal/fetch"
	"github.com/chapmanjacobd/how/internal/recipes"
)

// Model describes one downloadable Model2Vec static embedding model.
type Model struct {
	Description string
	Files       []fetch.File
}

// Models is the built-in model registry.
var Models = map[string]Model{
	"potion-base-8M": {
		Description: "8M parameters, 256 dimensions, about 30 MB. The previous default.",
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
	"blink-8M": {
		Description: "8M parameters, 256 dimensions, about 30 MB. The default.",
		Files: []fetch.File{
			{
				Name:   "model.safetensors",
				URL:    "https://huggingface.co/minishlab/blink-8M/resolve/54c84674b9493639220a4762db2ce261a61daa4d/model.safetensors",
				SHA256: "e10d60e7e4b2cbaafaf3282f1eec108b597047f8013088f77178aa2ef0055866",
				Size:   30720088,
			},
			{
				Name:   "tokenizer.json",
				URL:    "https://huggingface.co/minishlab/blink-8M/resolve/54c84674b9493639220a4762db2ce261a61daa4d/tokenizer.json",
				SHA256: "37cd76732f3877bd1863b9dbc209984ebd70f8361e4e322f8d06426848e0ced1",
				Size:   718504,
			},
			{
				Name:   "config.json",
				URL:    "https://huggingface.co/minishlab/blink-8M/resolve/54c84674b9493639220a4762db2ce261a61daa4d/config.json",
				SHA256: "daa72b103b89a3fe0a5620710f518b5723347301a0142eef7b0413600382fa9a",
				Size:   200,
			},
		},
	},
	"potion-code-16M-v2": {
		Description: "16M parameters, 256 dimensions, about 32 MB. Tuned for code retrieval.",
		Files: []fetch.File{
			{
				Name:   "model.safetensors",
				URL:    "https://huggingface.co/minishlab/potion-code-16M-v2/resolve/e9d2a44ca6a05ac6685f3b23709ea57eb7352d5b/model.safetensors",
				SHA256: "75cf7a6c2171b230ad19b1e7d8e0b1aee86da5a02af8e7cacedd9921d227623c",
				Size:   32490072,
			},
			{
				Name:   "tokenizer.json",
				URL:    "https://huggingface.co/minishlab/potion-code-16M-v2/resolve/e9d2a44ca6a05ac6685f3b23709ea57eb7352d5b/tokenizer.json",
				SHA256: "107bbdcbad4bff1d299b7a4c3a2fb17c52890688b7dd0e4c9deab79d3c4f3d45",
				Size:   1024340,
			},
			{
				Name:   "config.json",
				URL:    "https://huggingface.co/minishlab/potion-code-16M-v2/resolve/e9d2a44ca6a05ac6685f3b23709ea57eb7352d5b/config.json",
				SHA256: "148e5691a6fcc553437156859701fba017a1ba5d340b170f17e0f3668fb861a7",
				Size:   59,
			},
		},
	},
	"potion-retrieval-32M": {
		Description: "32M parameters, 512 dimensions, about 130 MB. Retrieval-tuned, slower first download.",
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

// AllPlatforms returns every platform directory that how indexes. The index
// is shared across platforms so changing the platform setting does not force
// a rebuild.
func AllPlatforms() []string {
	return []string{"common", "linux", "osx", "windows", "android", "freebsd", "netbsd", "openbsd", "sunos"}
}

// IndexName returns the cache key for a reference index built with model.
// Both source revisions and the recipe book are part of the name, so updating
// any of them builds a fresh index instead of reusing a stale one.
func IndexName(model string) string {
	return fmt.Sprintf("reference-%s-%s-%s-%s",
		ShortRevision(TldrSnapshot.Revision),
		ShortRevision(CheatSnapshot.Revision),
		sanitize(model),
		recipes.Fingerprint())
}

// ShortRevision returns the first twelve characters of a git revision.
func ShortRevision(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

func sanitize(value string) string {
	replacer := strings.NewReplacer("/", "-", "\\", "-", " ", "-", "..", "-")
	return replacer.Replace(value)
}
