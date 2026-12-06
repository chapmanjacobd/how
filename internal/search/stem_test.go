package search

import "testing"

func TestStemGroupsInflections(t *testing.T) {
	tests := []struct {
		words []string
		want  string
	}{
		{[]string{"file", "files"}, "fil"},
		{[]string{"large", "larger", "largest"}, "larg"},
		{[]string{"modify", "modified", "modifying"}, "modifi"},
		{[]string{"recursive", "recursively"}, "recursiv"},
		{[]string{"compress", "compressed", "compressing"}, "compress"},
		{[]string{"run", "running"}, "run"},
		{[]string{"create", "creating", "created"}, "creat"},
	}
	for _, tt := range tests {
		for _, word := range tt.words {
			if got := stem(word); got != tt.want {
				t.Errorf("stem(%q) = %q, want %q", word, got, tt.want)
			}
		}
	}
}
