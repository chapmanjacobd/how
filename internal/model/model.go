// Package model loads Model2Vec static embedding models and runs their
// tokenizer and mean-pooling inference in pure Go.
package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Model is a Model2Vec static embedding model.
type Model struct {
	tokenizer   *Tokenizer
	rows        int
	dim         int
	vectors     []float32
	normalize   bool
	maxLength   int
	unkID       int32
	fingerprint string
}

type modelConfig struct {
	Normalize *bool `json:"normalize"`
	MaxLength *int  `json:"max_length"`
}

type cacheMarker struct {
	Version int    `json:"version"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time"`
}

// LoadDir loads model.safetensors, tokenizer.json and config.json from dir.
func LoadDir(dir string) (*Model, error) {
	cfgData, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return nil, err
	}
	var cfg modelConfig
	if err := json.Unmarshal(cfgData, &cfg); err != nil {
		return nil, fmt.Errorf("parse config.json: %w", err)
	}
	normalize := true
	if cfg.Normalize != nil {
		normalize = *cfg.Normalize
	}
	maxLength := 512
	if cfg.MaxLength != nil && *cfg.MaxLength > 0 {
		maxLength = *cfg.MaxLength
	}

	tokenizer, err := LoadTokenizer(filepath.Join(dir, "tokenizer.json"))
	if err != nil {
		return nil, err
	}
	rows, dim, vectors, err := LoadEmbeddingMatrix(filepath.Join(dir, "model.safetensors"))
	if err != nil {
		return nil, err
	}

	return &Model{
		tokenizer:   tokenizer,
		rows:        rows,
		dim:         dim,
		vectors:     vectors,
		normalize:   normalize,
		maxLength:   maxLength,
		unkID:       tokenizer.unkID,
		fingerprint: fileFingerprint(dir, "model.safetensors", "tokenizer.json", "config.json"),
	}, nil
}

// Fingerprint identifies the model files that produced an embedding index.
// Downloaded model files carry a current JSON .sha256 marker, so pinned
// models are identified by content. Custom models without valid markers fall
// back to size and modification time.
func (m *Model) Fingerprint() string { return m.fingerprint }

func fileFingerprint(dir string, names ...string) string {
	var b strings.Builder
	for _, name := range names {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			b.WriteString(name + ":missing;")
			continue
		}
		if sum := readSHA256Marker(path + ".sha256"); sum != "" {
			fmt.Fprintf(&b, "%s:sha256:%s;", name, sum)
			continue
		}
		if marker, ok := readCacheMarker(path + ".sha256"); ok && marker.Size == info.Size() {
			// A copied file can keep its content marker while receiving a new
			// mtime. Confirm the content so a stale marker never acts as a
			// compatibility format.
			if sum, hashErr := hashFile(path); hashErr == nil {
				fmt.Fprintf(&b, "%s:sha256:%s;", name, sum)
				continue
			}
		}
		fmt.Fprintf(&b, "%s:%d:%d;", name, info.Size(), info.ModTime().UnixNano())
	}
	return b.String()
}

func readSHA256Marker(path string) string {
	marker, ok := readCacheMarker(path)
	if !ok {
		return ""
	}
	info, err := os.Stat(strings.TrimSuffix(path, ".sha256"))
	if err != nil || marker.Size != info.Size() || marker.ModTime != info.ModTime().UnixNano() {
		return ""
	}
	return marker.SHA256
}

func readCacheMarker(path string) (cacheMarker, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return cacheMarker{}, false
	}
	var marker cacheMarker
	if err := json.Unmarshal(data, &marker); err != nil ||
		marker.Version != 1 ||
		marker.Size < 0 ||
		len(marker.SHA256) != sha256.Size*2 {
		return cacheMarker{}, false
	}
	sum := strings.ToLower(marker.SHA256)
	if _, err := hex.DecodeString(sum); err != nil {
		return cacheMarker{}, false
	}
	marker.SHA256 = sum
	return marker, true
}

func hashFile(path string) (sum string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Dim returns the embedding dimension.
func (m *Model) Dim() int { return m.dim }

// Rows returns the vocabulary size of the embedding table.
func (m *Model) Rows() int { return m.rows }

// Embed embeds one text using mean pooling, skipping unknown tokens.
func (m *Model) Embed(text string) []float32 {
	out := make([]float32, m.dim)
	m.EmbedInto(text, out)
	return out
}

// EmbedInto embeds text into out, which must have length Dim().
func (m *Model) EmbedInto(text string, out []float32) {
	for i := range out {
		out[i] = 0
	}

	ids := m.tokenizer.Tokenize(text)
	if m.maxLength > 0 && len(ids) > m.maxLength {
		ids = ids[:m.maxLength]
	}

	count := 0
	for _, id := range ids {
		if id == m.unkID || id < 0 || int(id) >= m.rows {
			continue
		}
		row := int(id) * m.dim
		for j := 0; j < m.dim; j++ {
			out[j] += m.vectors[row+j]
		}
		count++
	}
	if count == 0 {
		return
	}

	inv := 1 / float32(count)
	var sumSquares float64
	for i := range out {
		out[i] *= inv
		sumSquares += float64(out[i] * out[i])
	}
	if m.normalize {
		norm := float32(math.Sqrt(sumSquares))
		if norm < 1e-12 {
			return
		}
		for i := range out {
			out[i] /= norm
		}
	}
}
