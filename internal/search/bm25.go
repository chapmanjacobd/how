package search

import (
	"math"
	"sort"
	"strings"
	"unicode"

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

func newBM25(entries []index.Entry) *bm25 {
	b := &bm25{
		postings: make(map[string][]posting),
		idf:      make(map[string]float64),
		scores:   make([]float64, len(entries)),
		norm:     make([]float64, len(entries)),
	}
	df := make(map[string]int)
	lengths := make([]int, len(entries))
	total := 0

	tf := make(map[string]int)
	for i, entry := range entries {
		clear(tf)
		addTokens(tf, entry.Title, 3)
		addTokens(tf, entry.Description, 4)
		addTokens(tf, entry.Command, 1)
		for _, keyword := range entry.Keywords {
			addTokens(tf, keyword, 2)
		}
		length := 0
		for term, count := range tf {
			b.postings[term] = append(b.postings[term], posting{entryIx: int32(i), tf: int32(count)})
			df[term]++
			length += count
		}
		lengths[i] = length
		total += length
	}

	avgdl := 1.0
	if len(entries) > 0 && total > 0 {
		avgdl = float64(total) / float64(len(entries))
	}
	for term, freq := range df {
		b.idf[term] = math.Log(1 + (float64(len(entries))-float64(freq)+0.5)/(float64(freq)+0.5))
	}
	for i, length := range lengths {
		b.norm[i] = 1 - bm25BParam + bm25BParam*float64(length)/avgdl
	}
	return b
}

func addTokens(tf map[string]int, text string, weight int) {
	for _, term := range tokenize(text) {
		tf[term] += weight
	}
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
	"that": true, "tell": true, "the": true, "this": true, "to": true,
	"using": true, "want": true, "what": true, "where": true, "why": true,
	"with": true, "you": true,
}

func tokenize(text string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		word := strings.ToLower(b.String())
		b.Reset()
		if stopWords[word] || len(word) < 2 {
			return
		}
		out = append(out, stem(word))
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}
