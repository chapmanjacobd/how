package model

import (
	"math"
	"path/filepath"
	"testing"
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

func vocabSize(tok *Tokenizer) int {
	maxID := 0
	for _, id := range tok.vocab {
		if int(id) > maxID {
			maxID = int(id)
		}
	}
	return maxID + 1
}
