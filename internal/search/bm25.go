package search

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chapmanjacobd/how/internal/index"
)

type posting struct {
	entryIx int32
	tf      int32
}

type bm25 struct {
	postings map[string][]posting
	idf      map[string]float64
	norm     []float64
	scores   []float64
}

const (
	bm25K1     = 1.2
	bm25BParam = 0.75
)

type termCount struct {
	term  string
	count int
}

func newBM25(entries []index.Entry) *bm25 {
	b := &bm25{
		postings: make(map[string][]posting),
		idf:      make(map[string]float64),
		scores:   make([]float64, len(entries)),
		norm:     make([]float64, len(entries)),
	}
	lengths := make([]int, len(entries))
	total := 0

	// One entry usually has a few dozen unique terms. A small linear table
	// avoids allocating and hashing a map for every reference row.
	tf := make([]termCount, 0, 32)
	for i, entry := range entries {
		tf = tf[:0]
		tf = addTokens(tf, entry.Title, 3)
		tf = addTokens(tf, entry.Description, 4)
		tf = addTokens(tf, entry.Command, 1)
		for _, keyword := range entry.Keywords {
			tf = addTokens(tf, keyword, 2)
		}
		length := 0
		for _, item := range tf {
			b.postings[item.term] = append(b.postings[item.term], posting{entryIx: int32(i), tf: int32(item.count)})
			length += item.count
		}
		lengths[i] = length
		total += length
	}

	avgdl := 1.0
	if len(entries) > 0 && total > 0 {
		avgdl = float64(total) / float64(len(entries))
	}
	for term, postings := range b.postings {
		freq := float64(len(postings))
		b.idf[term] = math.Log(1 + (float64(len(entries))-freq+0.5)/(freq+0.5))
	}
	for i, length := range lengths {
		b.norm[i] = 1 - bm25BParam + bm25BParam*float64(length)/avgdl
	}
	return b
}

func addTokens(tf []termCount, text string, weight int) []termCount {
	eachToken(text, func(term string) {
		for i := range tf {
			if tf[i].term == term {
				tf[i].count += weight
				return
			}
		}
		tf = append(tf, termCount{term: term, count: weight})
	})
	return tf
}

// scoreAll returns one BM25 score per entry. The returned slice is reused by
// the next call, so callers must consume it before scoring another query.
func (b *bm25) scoreAll(query map[string]float64) []float64 {
	for i := range b.scores {
		b.scores[i] = 0
	}
	terms := make([]string, 0, len(query))
	for term := range query {
		terms = append(terms, term)
	}
	sort.Strings(terms)
	for _, term := range terms {
		idf := b.idf[term]
		if idf == 0 {
			continue
		}
		weight := query[term]
		for _, p := range b.postings[term] {
			freq := float64(p.tf)
			b.scores[p.entryIx] += weight * idf * freq * (bm25K1 + 1) / (freq + bm25K1*b.norm[p.entryIx])
		}
	}
	return b.scores
}

var stopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "can": true, "do": true, "for": true, "from": true,
	"how": true, "i": true, "in": true, "into": true, "is": true, "it": true,
	"me": true, "my": true, "of": true, "on": true, "or": true, "please": true,
	"but": true, "that": true, "tell": true, "the": true, "this": true, "to": true,
	"using": true, "want": true, "what": true, "where": true, "why": true,
	"with": true, "you": true,
}

// tokenize returns the normalized words in text.
func tokenize(text string) []string {
	var out []string
	eachToken(text, func(term string) {
		out = append(out, term)
	})
	return out
}

// eachToken calls fn for every normalized word in text. The ASCII path slices
// the input instead of building a new string for every word, which matters
// when a query prepares BM25 statistics for the whole reference table.
func eachToken(text string, fn func(string)) {
	start := -1
	upper := false
	flush := func(end int) {
		if start < 0 {
			return
		}
		word := text[start:end]
		if upper {
			word = strings.ToLower(word)
		}
		start = -1
		upper = false
		if stopWords[word] || len(word) < 2 {
			return
		}
		fn(stem(word))
	}
	for i := 0; i < len(text); {
		c := text[i]
		if c < utf8.RuneSelf {
			if isASCIIWord(c) {
				if start < 0 {
					start = i
				}
				if c >= 'A' && c <= 'Z' {
					upper = true
				}
				i++
				continue
			}
			flush(i)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
			if r != unicode.ToLower(r) {
				upper = true
			}
			i += size
			continue
		}
		flush(i)
		i += size
	}
	flush(len(text))
}

func isASCIIWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
