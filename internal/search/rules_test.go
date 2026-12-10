package search

import (
	"strings"
	"testing"
)

func TestQueryWantsPrintedDocument(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{"print pdf cli", true},
		{"print a pdf", true},
		{"print document", true},
		{"print 2 copies of this document to the printer", true},
		{"print two copies to a specific printer", false},
		{"print pdf file information", false},
		{"print pdf metadata", false},
		{"print the contents of a file", false},
		{"print to pdf", false},
		{"print system information", false},
		{"show pdf metadata", false},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			words := make(map[string]bool)
			for _, word := range wordList(tt.query) {
				words[word] = true
			}
			if got := queryWantsPrintedDocument(tt.query, words); got != tt.want {
				t.Errorf("queryWantsPrintedDocument(%q) = %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestQueryNamesPrinter(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{"print pdf", false},
		{"print pdf to the default printer", false},
		{"print pdf to a named printer", true},
		{"print pdf to a specific printer", true},
		{"print pdf to printer office", false},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			words := make(map[string]bool)
			for _, word := range wordList(tt.query) {
				words[word] = true
			}
			if got := queryNamesPrinter(words); got != tt.want {
				t.Errorf("queryNamesPrinter(%q) = %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestSplitQueryConstraints(t *testing.T) {
	tests := []struct {
		query      string
		text       string
		exclusions []string
		hard       []string
	}{
		{"specific printer without libreoffice", "specific printer without libreoffice", []string{"libreoffice"}, nil},
		{"specific printer no libreoffice", "specific printer no libreoffice", []string{"libreoffice"}, nil},
		{"specific printer -libreoffice", "specific printer", nil, []string{"libreoffice"}},
		{"docker ps without truncating", "docker ps without truncating", []string{"truncating"}, nil},
		{"rm -rf directory", "rm -rf directory", nil, nil},
		{"cpdf -info file", "cpdf -info file", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got := splitQueryConstraints(tt.query)
			if got.text != tt.text {
				t.Errorf("splitQueryConstraints(%q).text = %q, want %q", tt.query, got.text, tt.text)
			}
			if strings.Join(got.exclusions, ",") != strings.Join(tt.exclusions, ",") {
				t.Errorf("splitQueryConstraints(%q).exclusions = %v, want %v", tt.query, got.exclusions, tt.exclusions)
			}
			if strings.Join(got.hardExclusions, ",") != strings.Join(tt.hard, ",") {
				t.Errorf("splitQueryConstraints(%q).hardExclusions = %v, want %v", tt.query, got.hardExclusions, tt.hard)
			}
		})
	}
}

func TestExcludedTextMatchesWordsAndAliases(t *testing.T) {
	tests := []struct {
		text string
		term string
		want bool
	}{
		{"libreoffice --pt {{printer}} {{files}}", "libreoffice", true},
		{"soffice --pt {{printer}} {{files}}", "libreoffice", true},
		{"Print files with a specific printer", "specific printer", true},
		{"lpr -P {{printer}} {{path}}", "libreoffice", false},
	}
	for _, tt := range tests {
		t.Run(tt.text+" excludes "+tt.term, func(t *testing.T) {
			if got := excludedText(tt.text, tt.term); got != tt.want {
				t.Errorf("excludedText(%q, %q) = %v, want %v", tt.text, tt.term, got, tt.want)
			}
		})
	}
}

func TestIsPrintCommand(t *testing.T) {
	tests := []struct {
		command string
		want    bool
	}{
		{"lp -d printer file.pdf", true},
		{"lpr file.pdf", true},
		{"SumatraPDF.exe -print-to-default file.pdf", true},
		{"libreoffice --pt printer file.pdf", true},
		{"Out-Printer -Name printer", true},
		{"lpstat -p", false},
		{"lpadmin -p printer -m everywhere", false},
		{"pdfinfo file.pdf", false},
		{"cpdf -info file.pdf", false},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			if got := isPrintCommand(tt.command); got != tt.want {
				t.Errorf("isPrintCommand(%q) = %v, want %v", tt.command, got, tt.want)
			}
		})
	}
}
