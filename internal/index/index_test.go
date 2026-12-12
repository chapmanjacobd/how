package index

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/gob"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type fakeEmbedder struct {
	dim  int
	vecs map[string][]float32
}

func saveTestIndex(t *testing.T) string {
	t.Helper()
	idx, err := Build(
		[]Entry{{Title: "tar", Description: "create an archive", Command: "tar czf out.tar.gz dir"}},
		fakeEmbedder{dim: 2},
		"test",
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "index.idx")
	if err := idx.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func mutateSerializedVector(t *testing.T, path string, offset int, value byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	headerLen := binary.LittleEndian.Uint64(data[len(magic):])
	vectorOffset := len(magic) + headerLengthSize + int(headerLen)
	if vectorOffset+offset >= len(data) {
		t.Fatalf("vector offset %d is outside index of %d bytes", offset, len(data)-vectorOffset)
	}
	data[vectorOffset+offset] = value
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mutateSerializedHeader(t *testing.T, path string, mutate func(*Index)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	prefixLen := len(magic) + headerLengthSize
	headerLen := binary.LittleEndian.Uint64(data[len(magic):prefixLen])
	headerStart := prefixLen
	headerEnd := headerStart + int(headerLen)
	gz, err := gzip.NewReader(bytes.NewReader(data[headerStart:headerEnd]))
	if err != nil {
		t.Fatal(err)
	}
	var metadata Index
	if err := gob.NewDecoder(gz).Decode(&metadata); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	mutate(&metadata)

	var header bytes.Buffer
	writer := gzip.NewWriter(&header)
	metadata.Vectors = nil
	if err := gob.NewEncoder(writer).Encode(&metadata); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var encodedLen [headerLengthSize]byte
	binary.LittleEndian.PutUint64(encodedLen[:], uint64(header.Len()))
	out := make([]byte, 0, len(data)-int(headerLen)+header.Len())
	out = append(out, data[:len(magic)]...)
	out = append(out, encodedLen[:]...)
	out = append(out, header.Bytes()...)
	out = append(out, data[headerEnd:]...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fakeEmbedder) Dim() int { return f.dim }

func (f fakeEmbedder) EmbedInto(text string, out []float32) {
	for i := range out {
		out[i] = 0
	}
	vec, ok := f.vecs[text]
	if !ok {
		vec = []float32{1, 0}
	}
	copy(out, vec)
}

func TestBuildQuantizesAndStoresSimilarity(t *testing.T) {
	entries := []Entry{
		{Title: "video", Description: "convert", Command: "ffmpeg -i a.mp4 b.mp4"},
		{Title: "audio", Description: "extract", Command: "ffmpeg -i a.mp4 a.mp3"},
	}
	embedder := fakeEmbedder{dim: 2, vecs: map[string][]float32{
		embeddingText(entries[0]): {1, 0},
		embeddingText(entries[1]): {0, 1},
	}}

	idx, err := Build(entries, embedder, "test")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if idx.Count() != 2 || idx.Dim != 2 {
		t.Fatalf("index shape = %d entries x %d dim", idx.Count(), idx.Dim)
	}

	if got := idx.Similarity([]float32{1, 0}, 0); math.Abs(got-1) > 1e-6 {
		t.Errorf("Similarity(video, video) = %v, want 1", got)
	}
	if got := idx.Similarity([]float32{1, 0}, 1); math.Abs(got) > 1e-6 {
		t.Errorf("Similarity(video, audio) = %v, want 0", got)
	}
}

func TestBuildNormalizesVectorsForCosineSimilarity(t *testing.T) {
	entries := []Entry{
		{Title: "horizontal", Description: "first", Command: "cmd a"},
		{Title: "diagonal", Description: "second", Command: "cmd b"},
	}
	embedder := fakeEmbedder{dim: 2, vecs: map[string][]float32{
		embeddingText(entries[0]): {3, 0},
		embeddingText(entries[1]): {1, 1},
	}}
	idx, err := Build(entries, embedder, "test")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if idx.Metric != MetricCosine {
		t.Errorf("Metric = %q, want %q", idx.Metric, MetricCosine)
	}

	// A [3 4] query has length 5. Against [1 0] the cosine is 3/5; against
	// the normalized [1 1] vector it is 7/(5*sqrt(2)).
	query := []float32{3, 4}
	if got, want := idx.Similarity(query, 0), 0.6; math.Abs(got-want) > 1e-4 {
		t.Errorf("Similarity([3 4], horizontal) = %v, want %v", got, want)
	}
	if got, want := idx.Similarity(query, 1), 7/(5*math.Sqrt2); math.Abs(got-want) > 1e-4 {
		t.Errorf("Similarity([3 4], diagonal) = %v, want %v", got, want)
	}
	if got := idx.Similarity([]float32{0, 0}, 0); got != 0 {
		t.Errorf("Similarity(zero query) = %v, want 0", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	entries := []Entry{
		{Title: "tar", Description: "create an archive", Command: "tar czf out.tar.gz dir", Platform: "common", Source: "test"},
	}
	idx, err := Build(entries, fakeEmbedder{dim: 2}, "test")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "index.idx")
	if err := idx.Save(path); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.Count() != 1 || loaded.Dim != 2 {
		t.Fatalf("loaded shape = %d x %d", loaded.Count(), loaded.Dim)
	}
	if !reflect.DeepEqual(loaded.Entries[0], entries[0]) {
		t.Errorf("loaded entry = %+v, want %+v", loaded.Entries[0], entries[0])
	}
	if got, want := loaded.Similarity([]float32{1, 0}, 0), idx.Similarity([]float32{1, 0}, 0); got != want {
		t.Errorf("loaded similarity = %v, want %v", got, want)
	}

	metadata, err := LoadMetadata(path)
	if err != nil {
		t.Fatalf("LoadMetadata() error = %v", err)
	}
	if metadata.Count() != 1 || metadata.Dim != 2 {
		t.Fatalf("metadata shape = %d x %d", metadata.Count(), metadata.Dim)
	}
	if len(metadata.Vectors) != 0 {
		t.Errorf("metadata vectors = %d, want 0", len(metadata.Vectors))
	}
	if !reflect.DeepEqual(metadata.Entries[0], entries[0]) {
		t.Errorf("metadata entry = %+v, want %+v", metadata.Entries[0], entries[0])
	}
	if got := metadata.Similarity([]float32{1, 0}, 0); got != 0 {
		t.Errorf("metadata similarity = %v, want 0", got)
	}
}

func TestLoadRejectsMutatedVectorData(t *testing.T) {
	tests := []struct {
		name  string
		value byte
	}{
		{name: "valid int8 with changed checksum", value: 1},
		{name: "int8 minimum", value: 0x80},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := saveTestIndex(t)
			mutateSerializedVector(t, path, 1, tt.value)

			loaders := []struct {
				name string
				load func(string) (*Index, error)
			}{
				{name: "full", load: Load},
				{name: "metadata", load: LoadMetadata},
			}
			for _, loader := range loaders {
				t.Run(loader.name, func(t *testing.T) {
					if _, err := loader.load(path); err == nil {
						t.Error("load error = nil, want malformed vector error")
					}
				})
			}
		})
	}
}

func TestLoadRejectsMutatedScaleData(t *testing.T) {
	tests := []struct {
		name  string
		value float32
	}{
		{name: "valid-looking but changed checksum", value: 0.5},
		{name: "zero", value: 0},
		{name: "not a number", value: float32(math.NaN())},
		{name: "infinity", value: float32(math.Inf(1))},
		{name: "negative", value: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := saveTestIndex(t)
			mutateSerializedHeader(t, path, func(metadata *Index) {
				metadata.Scales[0] = tt.value
			})

			loaders := []struct {
				name string
				load func(string) (*Index, error)
			}{
				{name: "full", load: Load},
				{name: "metadata", load: LoadMetadata},
			}
			for _, loader := range loaders {
				t.Run(loader.name, func(t *testing.T) {
					if _, err := loader.load(path); err == nil {
						t.Error("load error = nil, want malformed scale error")
					}
				})
			}
		})
	}
}

func TestLoadAcceptsIndexWithoutChecksum(t *testing.T) {
	path := saveTestIndex(t)
	mutateSerializedHeader(t, path, func(metadata *Index) {
		metadata.VectorChecksum = 0
	})

	if _, err := Load(path); err != nil {
		t.Fatalf("Load() error = %v, want legacy index to load", err)
	}
	if _, err := LoadMetadata(path); err != nil {
		t.Fatalf("LoadMetadata() error = %v, want legacy index to load", err)
	}
}

func TestSaveLoadPreservesDocsCatalog(t *testing.T) {
	entries := []Entry{{Title: "ls", Description: "list files", Command: "ls -l"}}
	catalog := DocsCatalog{
		"ls": {
			Name: "ls",
			Flags: []Flag{
				{Long: "--all", Short: "-a", Cues: []string{"hidden"}},
				{Long: "--recursive", Short: "-R", Cues: []string{"recursive"}},
				{
					Long:       "--sort",
					TakesValue: true,
					ValueName:  "WORD",
					Values:     []string{"none", "size", "time"},
					Cues:       []string{"sort"},
					Keywords:   []string{"largest", "first"},
				},
				{Long: "--output", TakesValue: true, ValueName: "FILE", ValueKind: "file", Attached: true},
			},
		},
	}
	idx, err := Build(entries, fakeEmbedder{dim: 2}, "test", WithDocs(catalog))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "index.idx")
	if err := idx.Save(path); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(loaded.Docs, catalog) {
		t.Errorf("loaded docs = %+v, want %+v", loaded.Docs, catalog)
	}

	metadata, err := LoadMetadata(path)
	if err != nil {
		t.Fatalf("LoadMetadata() error = %v", err)
	}
	if !reflect.DeepEqual(metadata.Docs, catalog) {
		t.Errorf("metadata docs = %+v, want %+v", metadata.Docs, catalog)
	}
}

func TestLoadRejectsTruncatedVectorSection(t *testing.T) {
	entries := []Entry{{Title: "tar", Description: "create an archive", Command: "tar czf out.tar.gz dir"}}
	idx, err := Build(entries, fakeEmbedder{dim: 2}, "test")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "index.idx")
	if err := idx.Save(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, info.Size()-1); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(path); err == nil {
		t.Error("Load() error = nil, want a size error")
	}
	if _, err := LoadMetadata(path); err == nil {
		t.Error("LoadMetadata() error = nil, want a size error")
	}
}

func TestBuildRequiresModel(t *testing.T) {
	entries := []Entry{{Title: "tar", Command: "tar xf archive.tar"}}
	if _, err := Build(entries, nil, "recipes"); err == nil {
		t.Fatal("Build() error = nil, want a model error")
	}
}

func TestDedupeKeepsFirstCommandAndOrder(t *testing.T) {
	tests := []struct {
		name    string
		entries []Entry
		want    []string
	}{
		{
			name: "identical commands",
			entries: []Entry{
				{Title: "tar", Command: "tar xf archive.tar"},
				{Title: "cheat tar", Command: "tar xf archive.tar"},
				{Title: "zip", Command: "unzip archive.zip"},
			},
			want: []string{"tar xf archive.tar", "unzip archive.zip"},
		},
		{
			name: "whitespace and inline comments do not create duplicates",
			entries: []Entry{
				{Title: "grep", Command: "grep -rn pattern dir"},
				{Title: "cheat grep", Command: "grep  -rn   pattern dir   # search recursively"},
			},
			want: []string{"grep -rn pattern dir"},
		},
		{
			name: "placeholder names do not create duplicates",
			entries: []Entry{
				{Title: "tldr cp", Command: "cp {{path/to/source}} {{path/to/destination}}"},
				{Title: "cheat cp", Command: "cp {{source-file}} {{destination-file}}"},
			},
			want: []string{"cp {{path/to/source}} {{path/to/destination}}"},
		},
		{
			name: "case-sensitive flags are distinct commands",
			entries: []Entry{
				{Title: "tar", Command: "tar -x file"},
				{Title: "tar", Command: "tar -X file"},
			},
			want: []string{"tar -x file", "tar -X file"},
		},
		{
			name: "go template fields are part of the command",
			entries: []Entry{
				{Title: "docker", Command: `docker ps --format '{{.Names}}'`},
				{Title: "docker", Command: `docker ps --format '{{.Ports}}'`},
				{Title: "docker", Command: `docker ps --format '{{.Status}}'`},
			},
			want: []string{
				`docker ps --format '{{.Names}}'`,
				`docker ps --format '{{.Ports}}'`,
				`docker ps --format '{{.Status}}'`,
			},
		},
		{
			name: "go template actions are part of the command",
			entries: []Entry{
				{Title: "gh", Command: `gh pr list --template '{{range .}}{{.number}}{{end}}'`},
				{Title: "gh", Command: `gh pr list --template '{{range .}}{{.title}}{{end}}'`},
				{Title: "gh", Command: `gh pr list --template '{{if .draft}}draft{{else}}ready{{end}}'`},
				{Title: "gh", Command: `gh pr list --template '{{if .published}}draft{{else}}ready{{end}}'`},
			},
			want: []string{
				`gh pr list --template '{{range .}}{{.number}}{{end}}'`,
				`gh pr list --template '{{range .}}{{.title}}{{end}}'`,
				`gh pr list --template '{{if .draft}}draft{{else}}ready{{end}}'`,
				`gh pr list --template '{{if .published}}draft{{else}}ready{{end}}'`,
			},
		},
		{
			name: "go template trim markers are part of the command",
			entries: []Entry{
				{Title: "docker", Command: `docker ps --format '{{- .Names -}}'`},
				{Title: "docker", Command: `docker ps --format '{{- .Ports -}}'`},
			},
			want: []string{
				`docker ps --format '{{- .Names -}}'`,
				`docker ps --format '{{- .Ports -}}'`,
			},
		},
		{
			name: "empty commands are skipped",
			entries: []Entry{
				{Title: "empty", Command: "   "},
				{Title: "ls", Command: "ls -l"},
			},
			want: []string{"ls -l"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Dedupe(tt.entries)
			var commands []string
			for _, entry := range got {
				commands = append(commands, entry.Command)
			}
			if !reflect.DeepEqual(commands, tt.want) {
				t.Errorf("commands = %v, want %v", commands, tt.want)
			}
		})
	}
}

func TestDedupeMergesDuplicateApplicabilityAndMetadata(t *testing.T) {
	entries := []Entry{
		{
			Title:         "copy",
			Description:   "Copy a file",
			Command:       "copy {{path}}",
			Platform:      "linux",
			Shell:         "bash",
			DisplayServer: "x11",
			Source:        "first source",
			Keywords:      []string{"file"},
		},
		{
			Title:         "copy",
			Description:   "Copy a file on Windows",
			Command:       "copy {{other}}",
			Platform:      "windows",
			Shell:         "powershell",
			DisplayServer: "windows",
			Source:        "second source",
			Keywords:      []string{"clipboard"},
			Recipe:        true,
			Project:       true,
		},
	}

	got := Dedupe(entries)
	if len(got) != 1 {
		t.Fatalf("Dedupe() returned %d entries, want 1", len(got))
	}
	entry := got[0]
	if entry.Command != entries[0].Command {
		t.Errorf("command = %q, want first command %q", entry.Command, entries[0].Command)
	}
	if entry.Platform != "linux,windows" {
		t.Errorf("platform = %q, want linux,windows", entry.Platform)
	}
	if entry.Shell != "bash,powershell" {
		t.Errorf("shell = %q, want bash,powershell", entry.Shell)
	}
	if entry.DisplayServer != "x11,windows" {
		t.Errorf("display server = %q, want x11,windows", entry.DisplayServer)
	}
	if entry.Source != "first source; second source" {
		t.Errorf("source = %q, want both sources", entry.Source)
	}
	if !reflect.DeepEqual(entry.Keywords, []string{"file", "clipboard"}) {
		t.Errorf("keywords = %v, want both keyword lists", entry.Keywords)
	}
	if !entry.Recipe || !entry.Project {
		t.Errorf("merged flags = recipe %v, project %v, want both true", entry.Recipe, entry.Project)
	}
}

func TestIndexSizeRejectsOverflow(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	tests := []struct {
		name    string
		count   int
		dim     int
		want    int
		wantErr bool
	}{
		{"valid", 2, 3, 6, false},
		{"negative count", -1, 3, 0, true},
		{"zero dimension", 2, 0, 0, true},
		{"count overflow", maxInt, 2, 0, true},
		{"dimension overflow", 2, maxInt/2 + 1, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := indexSize(tt.count, tt.dim)
			if (err != nil) != tt.wantErr {
				t.Fatalf("indexSize(%d, %d) error = %v, want error=%v", tt.count, tt.dim, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("indexSize(%d, %d) = %d, want %d", tt.count, tt.dim, got, tt.want)
			}
		})
	}
}

func TestValidateRejectsOverflowingShape(t *testing.T) {
	dim := int(^uint(0)>>1)/2 + 1
	idx := &Index{
		Version: FormatVersion,
		Metric:  MetricCosine,
		Dim:     dim,
		Entries: make([]Entry, 2),
		Scales:  make([]float32, 2),
	}
	if err := idx.validate(); err == nil {
		t.Fatal("validate() error = nil, want an overflow error")
	}
}

func TestLoadRejectsForeignFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.idx")
	if err := os.WriteFile(path, []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}
