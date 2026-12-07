package search

import "testing"

func TestCommandWordsSkipsEnvironmentAssignments(t *testing.T) {
	tests := []struct {
		name       string
		command    string
		wantFirst  string
		wantPrefix string
	}{
		{"plain command", "git clone {{url}}", "git", "git clone"},
		{"environment assignment", "GIT_LFS_SKIP_SMUDGE=1 git clone {{url}}", "git", "git clone"},
		{"multiple environment assignments", "A=1 B=2 make", "make", ""},
		{"quoted value is not an assignment", "TZ='Europe/Paris' date", "tz='europe/paris'", "tz='europe/paris' date"},
		{"lowercase name is not an assignment", "hex=ff printf", "hex=ff", "hex=ff printf"},
		{"assignment only", "FOO=bar", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotFirst, gotPrefix := commandWords(tt.command)
			if gotFirst != tt.wantFirst || gotPrefix != tt.wantPrefix {
				t.Errorf("commandWords(%q) = (%q, %q), want (%q, %q)",
					tt.command, gotFirst, gotPrefix, tt.wantFirst, tt.wantPrefix)
			}
		})
	}
}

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
