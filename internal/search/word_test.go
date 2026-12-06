package search

import "testing"

func TestTextContainsWord(t *testing.T) {
	tests := []struct {
		name string
		text string
		word string
		want bool
	}{
		{"exact match", "compress a file", "compress", true},
		{"plural suffix", "compress images", "image", true},
		{"word is longer than candidate", "image", "images", true},
		{"short candidate does not match", "gzip compress a file", "avif", false},
		{"single letter does not match", "a file", "avif", false},
		{"different word", "gzip compress a file", "video", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := textContainsWord(tt.text, tt.word); got != tt.want {
				t.Errorf("textContainsWord(%q, %q) = %v, want %v", tt.text, tt.word, got, tt.want)
			}
		})
	}
}
