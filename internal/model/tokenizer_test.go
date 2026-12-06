package model

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTokenizerMatchesRecordedTokenIDs(t *testing.T) {
	tok, err := LoadTokenizer(filepath.Join("testdata", "tokenizer.json"))
	if err != nil {
		t.Fatalf("LoadTokenizer() error = %v", err)
	}

	var want map[string][]int32
	data, err := os.ReadFile(filepath.Join("testdata", "tokens.json"))
	if err != nil {
		t.Fatalf("read tokens.json: %v", err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("parse tokens.json: %v", err)
	}

	for text, wantIDs := range want {
		got := tok.Tokenize(text)
		if len(got) == 0 && len(wantIDs) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, wantIDs) {
			t.Errorf("Tokenize(%q) = %v, want %v", text, got, wantIDs)
		}
	}
}

func TestPreTokenizeIsolatesPunctuation(t *testing.T) {
	got := preTokenize("git log -S x --oneline")
	want := []string{"git", "log", "-", "S", "x", "-", "-", "oneline"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("preTokenize() = %v, want %v", got, want)
	}
}
