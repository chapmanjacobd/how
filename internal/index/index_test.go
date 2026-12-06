package index

import (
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

func TestLoadRejectsForeignFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.idx")
	if err := os.WriteFile(path, []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load() error = nil, want error")
	}
}
