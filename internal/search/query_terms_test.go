package search

import "testing"

func TestQueryTermsExpandsStemmedPlurals(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"pictures", "imag"},
		{"containers", "dock"},
		{"hostnames", "nam"},
		{"folders", "directori"},
	}
	for _, tt := range tests {
		terms := queryTerms(tt.query)
		if _, ok := terms[tt.want]; !ok {
			t.Errorf("queryTerms(%q) = %v, want synonym %q", tt.query, terms, tt.want)
		}
	}
}
