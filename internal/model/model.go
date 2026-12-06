// Package model loads Model2Vec static embedding models and runs their
// tokenizer and mean-pooling inference in pure Go.
package model

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

// Model is a Model2Vec static embedding model.
type Model struct {
	tokenizer *Tokenizer
	rows      int
	dim       int
	vectors   []float32
	normalize bool
	maxLength int
	unkID     int32
}

type modelConfig struct {
	Normalize *bool `json:"normalize"`
	MaxLength *int  `json:"max_length"`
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
		tokenizer: tokenizer,
		rows:      rows,
		dim:       dim,
		vectors:   vectors,
		normalize: normalize,
		maxLength: maxLength,
		unkID:     tokenizer.unkID,
	}, nil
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

// Normalize normalizes v in place.
func Normalize(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x * x)
	}
	norm := float32(math.Sqrt(sum))
	if norm < 1e-12 {
		return
	}
	for i := range v {
		v[i] /= norm
	}
}
