// Package index stores the compiled command reference table: entries plus
// quantized static embeddings.
package index

import (
	"compress/gzip"
	"encoding/gob"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	magic         = "HOWIDX3\n"
	FormatVersion = 3
	// MetricCosine is the only similarity metric stored in an index. Vectors
	// are normalized before quantization, so a dot product with a normalized
	// query is the cosine similarity.
	MetricCosine = "cosine"
)

// Entry is one reference command.
type Entry struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Command     string   `json:"command"`
	Platform    string   `json:"platform"`
	Source      string   `json:"source,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
	Recipe      bool     `json:"recipe,omitempty"`
}

// Index is a compiled reference table.
type Index struct {
	Version int
	Source  string
	BuiltAt time.Time
	Dim     int
	Metric  string
	Entries []Entry
	// Vectors holds Count()*Dim signed 8-bit values. Each vector is scaled by
	// the matching entry in Scales before use. Vectors are normalized before
	// quantization, so MetricCosine applies to every index.
	Vectors []int8
	Scales  []float32
	// ModelFingerprint identifies the embedding model that produced Vectors.
	ModelFingerprint string
}

// Count returns the number of entries.
func (idx *Index) Count() int {
	return len(idx.Entries)
}

var (
	inlineCommentRE = regexp.MustCompile(`\s+#.*$`)
	placeholderRE   = regexp.MustCompile(`\{\{[^{}]*\}\}`)
)

// Dedupe removes entries with the same command, keeping the first. Sources
// such as tldr and cheat/cheatsheets overlap heavily, and the same command is
// not more useful just because two pages mention it.
func Dedupe(entries []Entry) []Entry {
	out := make([]Entry, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		key := commandKey(entry.Command)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, entry)
	}
	return out
}

func commandKey(command string) string {
	command = inlineCommentRE.ReplaceAllString(command, "")
	command = placeholderRE.ReplaceAllStringFunc(command, func(match string) string {
		key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}"))
		if strings.HasPrefix(key, ".") {
			// A Go template field such as {{.Names}} is part of the command,
			// not a how placeholder. Keep it so different docker --format
			// columns remain distinct commands.
			return match
		}
		return "_"
	})
	return strings.Join(strings.Fields(command), " ")
}

// Embedder is the subset of a static model needed to compile an index.
type Embedder interface {
	Dim() int
	EmbedInto(text string, out []float32)
}

// Build embeds entries with m and quantizes the vectors to int8.
func Build(entries []Entry, m Embedder, source string) (*Index, error) {
	if m == nil {
		return nil, fmt.Errorf("build index: nil model")
	}
	dim := m.Dim()
	if dim <= 0 {
		return nil, fmt.Errorf("build index: model has dimension %d", dim)
	}

	idx := &Index{
		Version: FormatVersion,
		Source:  source,
		BuiltAt: time.Now().UTC(),
		Dim:     dim,
		Metric:  MetricCosine,
		Entries: append([]Entry(nil), entries...),
		Vectors: make([]int8, 0, len(entries)*dim),
		Scales:  make([]float32, 0, len(entries)),
	}
	if fingerprinter, ok := m.(interface{ Fingerprint() string }); ok {
		idx.ModelFingerprint = fingerprinter.Fingerprint()
	}

	vec := make([]float32, dim)
	for _, entry := range entries {
		m.EmbedInto(embeddingText(entry), vec)
		normalize(vec)
		q, scale := quantize(vec)
		idx.Vectors = append(idx.Vectors, q...)
		idx.Scales = append(idx.Scales, scale)
	}
	return idx, nil
}

// normalize scales vec to unit length. A zero vector is left unchanged; it
// cannot match anything and keeps a zero scale.
func normalize(vec []float32) {
	var sumSquares float64
	for _, v := range vec {
		sumSquares += float64(v) * float64(v)
	}
	if sumSquares == 0 {
		return
	}
	inv := float32(1 / math.Sqrt(sumSquares))
	for i := range vec {
		vec[i] *= inv
	}
}

func embeddingText(entry Entry) string {
	// The command itself is already indexed lexically by BM25. Embedding the
	// natural-language title and description gives much better semantic
	// matches for short requests.
	text := entry.Title + " " + entry.Description
	for _, keyword := range entry.Keywords {
		text += " " + keyword
	}
	return text
}

func quantize(vec []float32) ([]int8, float32) {
	maxAbs := float32(0)
	for _, v := range vec {
		if a := float32(math.Abs(float64(v))); a > maxAbs {
			maxAbs = a
		}
	}
	if maxAbs == 0 {
		return make([]int8, len(vec)), 1
	}
	scale := maxAbs / 127
	out := make([]int8, len(vec))
	for i, v := range vec {
		q := int(math.Round(float64(v / scale)))
		if q > 127 {
			q = 127
		}
		if q < -127 {
			q = -127
		}
		out[i] = int8(q)
	}
	return out, scale
}

// Save writes idx to path atomically.
func (idx *Index) Save(path string) error {
	if err := idx.validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".how-index-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if _, err := tmp.WriteString(magic); err != nil {
		_ = tmp.Close()
		return err
	}
	gz := gzip.NewWriter(tmp)
	if err := gob.NewEncoder(gz).Encode(idx); err != nil {
		_ = gz.Close()
		_ = tmp.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Load reads a compiled index from path. It streams the file instead of
// reading it whole, which keeps peak memory down for large vector sections.
func Load(path string) (idx *Index, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	header := make([]byte, len(magic))
	if _, err := io.ReadFull(f, header); err != nil {
		return nil, fmt.Errorf("%s: not a how index", path)
	}
	if string(header) != magic {
		return nil, fmt.Errorf("%s: not a how index", path)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	defer func() {
		if closeErr := gz.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	var parsed Index
	if err := gob.NewDecoder(gz).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%s: decode index: %w", path, err)
	}
	if err := parsed.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &parsed, nil
}

func (idx *Index) validate() error {
	if idx.Version != FormatVersion {
		return fmt.Errorf("index format version %d, want %d", idx.Version, FormatVersion)
	}
	if idx.Dim <= 0 {
		return fmt.Errorf("index dimension %d", idx.Dim)
	}
	if idx.Metric != MetricCosine {
		return fmt.Errorf("index metric %q, want %q", idx.Metric, MetricCosine)
	}
	if len(idx.Vectors) != idx.Count()*idx.Dim {
		return fmt.Errorf("index has %d vectors, want %d", len(idx.Vectors), idx.Count()*idx.Dim)
	}
	if len(idx.Scales) != idx.Count() {
		return fmt.Errorf("index has %d scales, want %d", len(idx.Scales), idx.Count())
	}
	return nil
}

// Similarity returns the cosine similarity between query and entry i. Stored
// vectors are normalized before quantization, so the dot product only needs
// the query length as a divisor.
func (idx *Index) Similarity(query []float32, i int) float64 {
	if idx.Dim <= 0 || i < 0 || i >= idx.Count() || len(query) != idx.Dim {
		return 0
	}
	base := i * idx.Dim
	var dot, querySquares float32
	for j, q := range query {
		dot += q * float32(idx.Vectors[base+j])
		querySquares += q * q
	}
	if querySquares == 0 {
		return 0
	}
	return float64(dot*idx.Scales[i]) / math.Sqrt(float64(querySquares))
}
