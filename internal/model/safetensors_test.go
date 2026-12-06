package model

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEmbeddingMatrixReadsF32(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.safetensors")
	want := []float32{1.5, -2, 0.25, 4}

	header := map[string]any{
		"embeddings": map[string]any{
			"dtype":        "F32",
			"shape":        []int{2, 2},
			"data_offsets": []int{0, 16},
		},
	}
	data, err := encodeSafetensors(header, f32Bytes(want))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	rows, dim, got, err := LoadEmbeddingMatrix(path)
	if err != nil {
		t.Fatalf("LoadEmbeddingMatrix() error = %v", err)
	}
	if rows != 2 || dim != 2 {
		t.Errorf("shape = %d x %d, want 2 x 2", rows, dim)
	}
	if len(got) != len(want) {
		t.Fatalf("len(values) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("values[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestLoadEmbeddingMatrixReadsF16(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.safetensors")
	// 1.0, -2.0, 0.5 as IEEE-754 binary16.
	halves := []uint16{0x3C00, 0xC000, 0x3800}
	raw := make([]byte, len(halves)*2)
	for i, h := range halves {
		binary.LittleEndian.PutUint16(raw[i*2:], h)
	}
	header := map[string]any{
		"embeddings": map[string]any{
			"dtype":        "F16",
			"shape":        []int{1, 3},
			"data_offsets": []int{0, len(raw)},
		},
	}
	data, err := encodeSafetensors(header, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, got, err := LoadEmbeddingMatrix(path)
	if err != nil {
		t.Fatalf("LoadEmbeddingMatrix() error = %v", err)
	}
	want := []float32{1, -2, 0.5}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("values[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestLoadEmbeddingMatrixReadsAcrossChunkBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.safetensors")
	const dim = 20000
	want := make([]float32, dim)
	for i := range want {
		want[i] = float32(i)
	}
	raw := f32Bytes(want)
	header := map[string]any{
		"embeddings": map[string]any{
			"dtype":        "F32",
			"shape":        []int{1, dim},
			"data_offsets": []int{0, len(raw)},
		},
	}
	data, err := encodeSafetensors(header, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	rows, gotDim, got, err := LoadEmbeddingMatrix(path)
	if err != nil {
		t.Fatalf("LoadEmbeddingMatrix() error = %v", err)
	}
	if rows != 1 || gotDim != dim {
		t.Fatalf("shape = %d x %d, want 1 x %d", rows, gotDim, dim)
	}
	if len(got) != dim {
		t.Fatalf("len(values) = %d, want %d", len(got), dim)
	}
	for _, i := range []int{0, 8191, 8192, dim - 1} {
		if got[i] != want[i] {
			t.Errorf("values[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestFloat16InfinityIsNotNaN(t *testing.T) {
	got := float16ToFloat32(0x7C00)
	if !math.IsInf(float64(got), 1) {
		t.Errorf("float16ToFloat32(0x7C00) = %v, want +Inf", got)
	}
}

func encodeSafetensors(header map[string]any, payload []byte) ([]byte, error) {
	h, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	for len(h)%8 != 0 {
		h = append(h, ' ')
	}
	out := make([]byte, 8, 8+len(h)+len(payload))
	binary.LittleEndian.PutUint64(out, uint64(len(h)))
	out = append(out, h...)
	out = append(out, payload...)
	return out, nil
}

func f32Bytes(values []float32) []byte {
	out := make([]byte, len(values)*4)
	for i, v := range values {
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}
