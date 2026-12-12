// Package index stores the compiled command reference table: entries plus
// quantized static embeddings.
package index

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"hash/crc64"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	magic         = "HOWIDX8\n"
	FormatVersion = 8
	// MetricCosine is the only similarity metric stored in an index. Vectors
	// are normalized before quantization, so a dot product with a normalized
	// query is the cosine similarity.
	MetricCosine = "cosine"

	// The file is magic, a uint64 header length, a gzip-compressed gob header,
	// then the raw int8 vectors. Keeping vectors out of the gzip stream lets a
	// lexical query avoid retaining them; the optional header checksum still
	// lets loaders verify the serialized vector section.
	headerLengthSize     = 8
	maxHeaderSize        = 64 << 20
	maxDecodedHeaderSize = 256 << 20
)

// Entry is one reference command.
type Entry struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Command     string `json:"command"`
	Platform    string `json:"platform"`
	// Shell restricts an entry to one or more shell families, such as
	// "bash", "zsh", "fish", "nushell", "elvish", "xonsh", "murex",
	// "powershell", "cmd", "posix", or a comma-separated combination. Empty
	// and "common" mean the command is shell-independent.
	Shell string `json:"shell,omitempty"`
	// DisplayServer restricts an entry to X11, Wayland, Windows, macOS, or a
	// comma-separated combination. Empty and "common" mean the command works
	// in every display environment.
	DisplayServer string   `json:"display_server,omitempty"`
	Source        string   `json:"source,omitempty"`
	Keywords      []string `json:"keywords,omitempty"`
	Recipe        bool     `json:"recipe,omitempty"`
	// Project marks a recipe loaded from the current project directory. Project
	// entries are only eligible inside that project and rank above the global
	// reference table when they match.
	Project bool `json:"project,omitempty"`
}

// CheatPageName returns the single-token page name used to group a cheat
// sheet in the gallery, or an empty string for other entries.
func CheatPageName(entry Entry) string {
	source := strings.ToLower(entry.Source)
	if !strings.Contains(source, "github.com/cheat/cheatsheets/") {
		return ""
	}
	name := strings.TrimSpace(entry.Title)
	if name == "" || strings.ContainsAny(name, " \t") {
		return ""
	}
	return name
}

// Flag is one documented command-line option. Man page prose is reduced to the
// cue words and keywords its description matched before the option reaches the
// index.
type Flag struct {
	Long       string
	Short      string
	TakesValue bool
	// ValueName is the documented name of the option's value, such as WORD,
	// PATTERN, FILE, or date.
	ValueName string
	// Values holds a closed set of documented choices for a value-taking
	// option.
	Values []string
	// ValueKind identifies a typed value, such as file, directory, user, or
	// host. It lets the composer leave a placeholder instead of guessing.
	ValueKind string
	// Attached is true for a short option whose value is written directly
	// after it, such as -Olevel.
	Attached bool
	// Cues holds the query words whose meaning this flag's documentation
	// matched, such as "recursive" for --recursive.
	Cues []string
	// Keywords holds a compact, bounded set of description words used only as
	// a conservative fallback when no named modifier matched.
	Keywords []string
}

// CommandDocs is the option vocabulary for one command or subcommand.
type CommandDocs struct {
	Name           string
	FromCompletion bool
	Flags          []Flag
}

// DocsCatalog maps a documentation name, such as "git" or "git-log", to the
// options found in local man pages and completion files when the index was
// built.
type DocsCatalog map[string]CommandDocs

// Index is a compiled reference table.
type Index struct {
	Version int
	Source  string
	BuiltAt time.Time
	Dim     int
	Metric  string
	Entries []Entry
	// Docs is the option vocabulary captured from local documentation when the
	// index was built. Commands missing here fall back to a live lookup.
	Docs DocsCatalog
	// Vectors holds Count()*Dim signed 8-bit values. Each vector is scaled by
	// the matching entry in Scales before use. Vectors are normalized before
	// quantization, so MetricCosine applies to every index.
	Vectors []int8
	Scales  []float32
	// VectorChecksum is a CRC-64 of Scales followed by Vectors. A zero value
	// means no checksum is available, as in indexes written before checksums
	// were added.
	VectorChecksum uint64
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

// Dedupe removes entries with the same command, keeping the first entry's
// presentation while merging metadata from all matching entries. Sources
// such as tldr and cheat/cheatsheets overlap heavily, and the same command is
// not more useful just because two pages mention it.
func Dedupe(entries []Entry) []Entry {
	out := make([]Entry, 0, len(entries))
	positions := make(map[string]int, len(entries))
	for _, entry := range entries {
		key := commandKey(entry.Command)
		if key == "" {
			continue
		}
		if position, ok := positions[key]; ok {
			out[position] = mergeEntryMetadata(out[position], entry)
			continue
		}
		positions[key] = len(out)
		out = append(out, entry)
	}
	return out
}

// mergeEntryMetadata preserves the first entry's title, description, and
// command while retaining all applicability and provenance information from
// duplicate entries.
func mergeEntryMetadata(base, extra Entry) Entry {
	base.Platform = mergeApplicability(base.Platform, extra.Platform)
	base.Shell = mergeApplicability(base.Shell, extra.Shell)
	base.DisplayServer = mergeApplicability(base.DisplayServer, extra.DisplayServer)
	base.Source = mergeMetadataValue(base.Source, extra.Source)
	base.Keywords = mergeStrings(base.Keywords, extra.Keywords)
	base.Recipe = base.Recipe || extra.Recipe
	base.Project = base.Project || extra.Project
	if base.Title == "" {
		base.Title = extra.Title
	}
	if base.Description == "" {
		base.Description = extra.Description
	}
	return base
}

func mergeApplicability(first, second string) string {
	first = strings.TrimSpace(first)
	second = strings.TrimSpace(second)
	if first == "" && second == "" {
		return ""
	}
	if isUniversalApplicability(first) || isUniversalApplicability(second) {
		return "common"
	}
	return mergeCSV(first, second)
}

func isUniversalApplicability(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "common", "all":
		return true
	default:
		return false
	}
}

func mergeCSV(first, second string) string {
	parts := make([]string, 0, 2)
	seen := make(map[string]bool)
	for _, value := range []string{first, second} {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			key := strings.ToLower(part)
			if seen[key] {
				continue
			}
			seen[key] = true
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ",")
}

func mergeMetadataValue(first, second string) string {
	first = strings.TrimSpace(first)
	second = strings.TrimSpace(second)
	switch {
	case first == "":
		return second
	case second == "" || first == second:
		return first
	default:
		return first + "; " + second
	}
}

func mergeStrings(first, second []string) []string {
	if len(second) == 0 {
		return first
	}
	out := append([]string(nil), first...)
	seen := make(map[string]bool, len(out)+len(second))
	for _, value := range out {
		seen[value] = true
	}
	for _, value := range second {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func commandKey(command string) string {
	command = inlineCommentRE.ReplaceAllString(command, "")
	command = placeholderRE.ReplaceAllStringFunc(command, func(match string) string {
		if isGoTemplate(match) {
			// A Go template action such as {{.Names}} or {{range .}} is part of
			// the command, not a how placeholder. Keep it so different columns
			// and template bodies remain distinct commands.
			return match
		}
		return "_"
	})
	return strings.Join(strings.Fields(command), " ")
}

// isGoTemplate reports whether a {{...}} match is a Go template action rather
// than a how placeholder. Go template actions start with a field, variable,
// string, comment, parenthesized pipeline, or keyword. how placeholders are
// lowercase names and alternatives.
func isGoTemplate(match string) bool {
	key := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}"))
	key = strings.TrimSpace(strings.TrimPrefix(key, "-"))
	key = strings.TrimSpace(strings.TrimSuffix(key, "-"))
	if key == "" {
		return false
	}
	switch key[0] {
	case '.', '$', '"', '`', '(':
		return true
	case '/':
		return strings.HasPrefix(key, "/*")
	}
	for _, keyword := range []string{
		"range", "if", "with", "define", "template", "block",
		"end", "else", "break", "continue",
	} {
		if key == keyword || strings.HasPrefix(key, keyword+" ") {
			return true
		}
	}
	return false
}

// Embedder is the subset of a static model needed to compile an index.
type Embedder interface {
	Dim() int
	EmbedInto(text string, out []float32)
}

// BuildOption configures optional index content.
type BuildOption func(*buildOptions)

type buildOptions struct {
	docs DocsCatalog
}

// WithDocs stores the local documentation option catalog in the index.
func WithDocs(catalog DocsCatalog) BuildOption {
	return func(options *buildOptions) {
		options.docs = catalog
	}
}

// Build embeds entries with m and quantizes the vectors to int8.
func Build(entries []Entry, m Embedder, source string, opts ...BuildOption) (*Index, error) {
	if m == nil {
		return nil, fmt.Errorf("build index: nil model")
	}
	dim := m.Dim()
	if dim <= 0 {
		return nil, fmt.Errorf("build index: model has dimension %d", dim)
	}

	var options buildOptions
	for _, opt := range opts {
		opt(&options)
	}

	size, err := indexSize(len(entries), dim)
	if err != nil {
		return nil, fmt.Errorf("build index: %w", err)
	}
	idx := &Index{
		Version: FormatVersion,
		Source:  source,
		BuiltAt: time.Now().UTC(),
		Dim:     dim,
		Metric:  MetricCosine,
		Entries: append([]Entry(nil), entries...),
		Docs:    options.docs,
		Vectors: make([]int8, 0, size),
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

	var header bytes.Buffer
	gz := gzip.NewWriter(&header)
	metadata := *idx
	metadata.Vectors = nil
	metadata.VectorChecksum = vectorChecksum(idx.Scales, idx.Vectors)
	if err := gob.NewEncoder(gz).Encode(&metadata); err != nil {
		_ = gz.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if header.Len() > maxHeaderSize {
		return fmt.Errorf("index header is %d bytes, limit %d", header.Len(), maxHeaderSize)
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
	var size [headerLengthSize]byte
	binary.LittleEndian.PutUint64(size[:], uint64(header.Len()))
	if _, err := tmp.Write(size[:]); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(header.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}

	const chunkSize = 64 << 10
	buf := make([]byte, chunkSize)
	for offset := 0; offset < len(idx.Vectors); {
		n := min(chunkSize, len(idx.Vectors)-offset)
		for i := 0; i < n; i++ {
			buf[i] = byte(idx.Vectors[offset+i])
		}
		if _, err := tmp.Write(buf[:n]); err != nil {
			_ = tmp.Close()
			return err
		}
		offset += n
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Load reads a compiled index from path, including its vector section.
func Load(path string) (*Index, error) {
	return load(path, true)
}

// LoadMetadata reads the metadata without retaining the vector section.
// Lexical searches and status commands only need the metadata, but the vector
// bytes are still scanned to reject malformed or corrupted indexes.
func LoadMetadata(path string) (*Index, error) {
	return load(path, false)
}

func load(path string, withVectors bool) (idx *Index, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	prefix := make([]byte, len(magic)+headerLengthSize)
	if _, err := io.ReadFull(f, prefix); err != nil {
		return nil, fmt.Errorf("%s: not a how index", path)
	}
	if string(prefix[:len(magic)]) != magic {
		return nil, fmt.Errorf("%s: not a how index", path)
	}
	headerLen := binary.LittleEndian.Uint64(prefix[len(magic):])
	if headerLen == 0 || headerLen > maxHeaderSize {
		return nil, fmt.Errorf("%s: invalid index header length %d", path, headerLen)
	}

	header := make([]byte, headerLen)
	if _, err := io.ReadFull(f, header); err != nil {
		return nil, fmt.Errorf("%s: read index header: %w", path, err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(header))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var parsed Index
	decodeErr := gob.NewDecoder(io.LimitReader(gz, maxDecodedHeaderSize)).Decode(&parsed)
	closeErr := gz.Close()
	if decodeErr != nil {
		return nil, fmt.Errorf("%s: decode index: %w", path, decodeErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("%s: %w", path, closeErr)
	}
	if err := parsed.validateMetadata(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	vectorCount, err := indexSize(parsed.Count(), parsed.Dim)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	vectorOffset := int64(len(magic)+headerLengthSize) + int64(headerLen)
	if int64(vectorCount) > math.MaxInt64-vectorOffset {
		return nil, fmt.Errorf("%s: index vector section is too large", path)
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if want := vectorOffset + int64(vectorCount); info.Size() != want {
		return nil, fmt.Errorf("%s: index size %d, want %d", path, info.Size(), want)
	}
	if !withVectors {
		actualChecksum, err := scanVectorSection(f, parsed.Count(), parsed.Dim, parsed.Scales)
		if err != nil {
			return nil, fmt.Errorf("%s: read index vectors: %w", path, err)
		}
		if err := parsed.validateChecksum(actualChecksum); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return &parsed, nil
	}

	raw := make([]byte, vectorCount)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, fmt.Errorf("%s: read index vectors: %w", path, err)
	}
	parsed.Vectors = make([]int8, len(raw))
	for i, b := range raw {
		parsed.Vectors[i] = int8(b)
	}
	if err := parsed.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := parsed.validateChecksum(vectorChecksum(parsed.Scales, parsed.Vectors)); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &parsed, nil
}

func indexSize(count, dim int) (int, error) {
	if count < 0 || dim <= 0 {
		return 0, fmt.Errorf("invalid index shape %d x %d", count, dim)
	}
	if count > int(^uint(0)>>1)/dim {
		return 0, fmt.Errorf("index shape %d x %d overflows", count, dim)
	}
	return count * dim, nil
}

func (idx *Index) validateCommon() error {
	if idx.Version != FormatVersion {
		return fmt.Errorf("index format version %d, want %d", idx.Version, FormatVersion)
	}
	if idx.Dim <= 0 {
		return fmt.Errorf("index dimension %d", idx.Dim)
	}
	if idx.Metric != MetricCosine {
		return fmt.Errorf("index metric %q, want %q", idx.Metric, MetricCosine)
	}
	if len(idx.Scales) != idx.Count() {
		return fmt.Errorf("index has %d scales, want %d", len(idx.Scales), idx.Count())
	}
	for i, scale := range idx.Scales {
		if !isValidScale(scale) {
			return fmt.Errorf("index scale %d is invalid: %v", i, scale)
		}
	}
	return nil
}

func (idx *Index) validateMetadata() error {
	if err := idx.validateCommon(); err != nil {
		return err
	}
	if len(idx.Vectors) != 0 {
		return fmt.Errorf("index header contains %d vectors", len(idx.Vectors))
	}
	return nil
}

func (idx *Index) validate() error {
	if err := idx.validateCommon(); err != nil {
		return err
	}
	size, err := indexSize(idx.Count(), idx.Dim)
	if err != nil {
		return err
	}
	if len(idx.Vectors) != size {
		return fmt.Errorf("index has %d vectors, want %d", len(idx.Vectors), size)
	}
	for i, vector := range idx.Vectors {
		if vector == -128 {
			return fmt.Errorf("index vector %d has invalid value %d", i, vector)
		}
	}
	return nil
}

func isValidScale(scale float32) bool {
	return scale > 0 && scale <= 1 && !math.IsNaN(float64(scale)) && !math.IsInf(float64(scale), 0)
}

func (idx *Index) validateChecksum(actual uint64) error {
	if idx.VectorChecksum != 0 && idx.VectorChecksum != actual {
		return fmt.Errorf("index vector checksum %x, want %x", actual, idx.VectorChecksum)
	}
	return nil
}

var vectorChecksumTable = crc64.MakeTable(crc64.ECMA)

func vectorChecksum(scales []float32, vectors []int8) uint64 {
	checksum := scaleChecksum(scales)
	const chunkSize = 64 << 10
	buf := make([]byte, chunkSize)
	for offset := 0; offset < len(vectors); {
		n := min(chunkSize, len(vectors)-offset)
		for i := 0; i < n; i++ {
			buf[i] = byte(vectors[offset+i])
		}
		checksum = crc64.Update(checksum, vectorChecksumTable, buf[:n])
		offset += n
	}
	return checksum
}

func scaleChecksum(scales []float32) uint64 {
	var encoded [4]byte
	var checksum uint64
	for _, scale := range scales {
		binary.LittleEndian.PutUint32(encoded[:], math.Float32bits(scale))
		checksum = crc64.Update(checksum, vectorChecksumTable, encoded[:])
	}
	return checksum
}

func scanVectorSection(r io.Reader, count, dim int, scales []float32) (uint64, error) {
	const chunkSize = 64 << 10
	buf := make([]byte, min(chunkSize, dim))
	checksum := scaleChecksum(scales)
	for row := 0; row < count; row++ {
		for remaining := dim; remaining > 0; {
			n := min(len(buf), remaining)
			if _, err := io.ReadFull(r, buf[:n]); err != nil {
				return 0, err
			}
			checksum = crc64.Update(checksum, vectorChecksumTable, buf[:n])
			for i, value := range buf[:n] {
				if int8(value) == -128 {
					return 0, fmt.Errorf("vector %d has invalid value %d", row*dim+i, int8(value))
				}
			}
			remaining -= n
		}
	}
	return checksum, nil
}

// Similarity returns the cosine similarity between query and entry i. Stored
// vectors are normalized before quantization, so the dot product only needs
// the query length as a divisor.
func (idx *Index) Similarity(query []float32, i int) float64 {
	if idx.Dim <= 0 || i < 0 || i >= idx.Count() || len(query) != idx.Dim {
		return 0
	}
	base := i * idx.Dim
	if base+idx.Dim > len(idx.Vectors) {
		return 0
	}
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
