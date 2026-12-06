package search

import (
	"math"
	"strings"
	"unicode"

	"github.com/chapmanjacobd/how/internal/index"
)

type bm25Doc struct {
	tf     map[string]int
	length int
}

type bm25 struct {
	docs  []bm25Doc
	idf   map[string]float64
	avgdl float64
}

func newBM25(entries []index.Entry) *bm25 {
	docs := make([]bm25Doc, len(entries))
	df := make(map[string]int)
	total := 0

	for i, entry := range entries {
		tf := make(map[string]int)
		addTokens(tf, entry.Title, 3)
		addTokens(tf, entry.Description, 4)
		addTokens(tf, entry.Command, 1)
		for _, keyword := range entry.Keywords {
			addTokens(tf, keyword, 2)
		}
		length := 0
		for term, count := range tf {
			length += count
			df[term]++
		}
		docs[i] = bm25Doc{tf: tf, length: length}
		total += length
	}

	avgdl := 1.0
	if len(docs) > 0 && total > 0 {
		avgdl = float64(total) / float64(len(docs))
	}
	idf := make(map[string]float64, len(df))
	n := float64(len(docs))
	for term, freq := range df {
		idf[term] = math.Log(1 + (n-float64(freq)+0.5)/(float64(freq)+0.5))
	}
	return &bm25{docs: docs, idf: idf, avgdl: avgdl}
}

func addTokens(tf map[string]int, text string, weight int) {
	for _, term := range tokenize(text) {
		tf[term] += weight
	}
}

func (b *bm25) score(query map[string]float64, i int) float64 {
	if i < 0 || i >= len(b.docs) {
		return 0
	}
	doc := b.docs[i]
	const k1 = 1.2
	const bParam = 0.75
	dl := float64(doc.length)
	denomNorm := 1 - bParam + bParam*dl/b.avgdl

	var score float64
	for term, weight := range query {
		f := doc.tf[term]
		if f == 0 {
			continue
		}
		idf := b.idf[term]
		freq := float64(f)
		score += weight * idf * freq * (k1 + 1) / (freq + k1*denomNorm)
	}
	return score
}

var stopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "by": true, "can": true, "do": true, "for": true, "from": true,
	"how": true, "i": true, "in": true, "into": true, "is": true, "it": true,
	"me": true, "my": true, "of": true, "on": true, "or": true, "that": true,
	"the": true, "this": true, "to": true, "using": true, "want": true,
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
