package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEmbedMeanPoolsAndNormalizes(t *testing.T) {
	tok, err := LoadTokenizer(filepath.Join("testdata", "tokenizer.json"))
	if err != nil {
		t.Fatalf("LoadTokenizer() error = %v", err)
	}

	hello := tok.Tokenize("hello")
	world := tok.Tokenize("world")
	if len(hello) != 1 || len(world) != 1 {
		t.Fatalf("expected single-token words, got hello=%v world=%v", hello, world)
	}

	const dim = 2
	vectors := make([]float32, vocabSize(tok)*dim)
	vectors[int(hello[0])*dim] = 1
	vectors[int(hello[0])*dim+1] = 0
	vectors[int(world[0])*dim] = 0
	vectors[int(world[0])*dim+1] = 1

	m := &Model{
		tokenizer: tok,
		rows:      vocabSize(tok),
		dim:       dim,
		vectors:   vectors,
		normalize: true,
		maxLength: 512,
		unkID:     tok.unkID,
	}

	got := m.Embed("hello world")
	want := float32(1 / math.Sqrt2)
	if math.Abs(float64(got[0]-want)) > 1e-6 || math.Abs(float64(got[1]-want)) > 1e-6 {
		t.Errorf("Embed(hello world) = %v, want [%v %v]", got, want, want)
	}
}

func TestEmbedEmptyTextIsZeroVector(t *testing.T) {
	tok, err := LoadTokenizer(filepath.Join("testdata", "tokenizer.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := &Model{
		tokenizer: tok,
		rows:      vocabSize(tok),
		dim:       3,
		vectors:   make([]float32, vocabSize(tok)*3),
		normalize: true,
		maxLength: 512,
		unkID:     tok.unkID,
	}
	got := m.Embed("   ")
	for i, v := range got {
		if v != 0 {
			t.Errorf("got[%d] = %v, want 0", i, v)
		}
	}
}

func TestReadSHA256MarkerRequiresCurrentFileMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "model.safetensors")
	content := []byte("weights")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	writeMarker := func() {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		marker, err := json.Marshal(cacheMarker{
			Version: 1,
			SHA256:  hex.EncodeToString(sum[:]),
			Size:    info.Size(),
			ModTime: info.ModTime().UnixNano(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".sha256", append(marker, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writeMarker()
	if got := readSHA256Marker(path + ".sha256"); got != hex.EncodeToString(sum[:]) {
		t.Errorf("readSHA256Marker() = %q, want current marker checksum", got)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if got := readSHA256Marker(path + ".sha256"); got != "" {
		t.Errorf("readSHA256Marker() after mtime change = %q, want empty", got)
	}
	if err := os.WriteFile(path+".sha256", []byte(strings.Repeat("a", 64)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readSHA256Marker(path + ".sha256"); got != "" {
		t.Errorf("readSHA256Marker() accepted a legacy marker = %q", got)
	}
}

func TestFingerprintUsesChecksumMarkers(t *testing.T) {
	dir := t.TempDir()
	names := []string{"model.safetensors", "tokenizer.json", "config.json"}
	for _, name := range names {
		path := filepath.Join(dir, name)
		content := []byte("weights")
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(content)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		marker, err := json.Marshal(cacheMarker{
			Version: 1,
			SHA256:  hex.EncodeToString(sum[:]),
			Size:    info.Size(),
			ModTime: info.ModTime().UnixNano(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".sha256", append(marker, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	first := fileFingerprint(dir, names...)
	old := time.Now().Add(-time.Hour)
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if got := fileFingerprint(dir, names...); got != first {
		t.Errorf("fingerprint changed when only mtimes changed:\n got %s\nwant %s", got, first)
	}

	path := filepath.Join(dir, "model.safetensors")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	marker, err := json.Marshal(cacheMarker{
		Version: 1,
		SHA256:  strings.Repeat("b", 64),
		Size:    info.Size(),
		ModTime: info.ModTime().UnixNano(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".sha256", append(marker, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := fileFingerprint(dir, names...); got == first {
		t.Error("fingerprint did not change when a model checksum changed")
	}
}

func TestFingerprintDoesNotUseLegacyMarkers(t *testing.T) {
	dir := t.TempDir()
	names := []string{"model.safetensors", "tokenizer.json", "config.json"}
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("weights"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".sha256", []byte(strings.Repeat("a", 64)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	first := fileFingerprint(dir, names...)
	old := time.Now().Add(-time.Hour)
	for _, name := range names {
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if got := fileFingerprint(dir, names...); got == first {
		t.Error("fingerprint reused a legacy raw marker after an mtime change")
	}
}

func vocabSize(tok *Tokenizer) int {
	maxID := 0
	for _, id := range tok.vocab {
		if int(id) > maxID {
			maxID = int(id)
		}
	}
	return maxID + 1
}
