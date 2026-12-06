package model

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type tokenizerJSON struct {
	AddedTokens  []addedTokenJSON  `json:"added_tokens"`
	Normalizer   *normalizerJSON   `json:"normalizer"`
	PreTokenizer *preTokenizerJSON `json:"pre_tokenizer"`
	Model        modelJSON         `json:"model"`
}

type addedTokenJSON struct {
	Content    string `json:"content"`
	ID         int    `json:"id"`
	Special    bool   `json:"special"`
	Normalized bool   `json:"normalized"`
	SingleWord bool   `json:"single_word"`
	Lstrip     bool   `json:"lstrip"`
	Rstrip     bool   `json:"rstrip"`
}

type normalizerJSON struct {
	Type               string `json:"type"`
	CleanText          bool   `json:"clean_text"`
	HandleChineseChars bool   `json:"handle_chinese_chars"`
	StripAccents       *bool  `json:"strip_accents"`
	Lowercase          bool   `json:"lowercase"`
}

type preTokenizerJSON struct {
	Type          string             `json:"type"`
	PreTokenizers []preTokenizerJSON `json:"pretokenizers"`
}

type modelJSON struct {
	Type                    string         `json:"type"`
	UnkToken                string         `json:"unk_token"`
	ContinuingSubwordPrefix string         `json:"continuing_subword_prefix"`
	MaxInputCharsPerWord    int            `json:"max_input_chars_per_word"`
	Vocab                   map[string]int `json:"vocab"`
}

type addedToken struct {
	content string
	id      int32
}

// Tokenizer is a BERT WordPiece tokenizer compatible with Model2Vec's
// WordPiece models. It intentionally implements the pipeline used by
// tokenizer.json files (BertNormalizer + BertPreTokenizer + WordPiece)
// rather than every possible Hugging Face tokenizer configuration.
type Tokenizer struct {
	vocab         map[string]int32
	unkID         int32
	maxChars      int
	contPrefix    string
	lowercase     bool
	stripAccents  bool
	cleanText     bool
	handleChinese bool
	added         []addedToken
}

// LoadTokenizer reads a tokenizer.json file.
func LoadTokenizer(path string) (*Tokenizer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseTokenizer(data)
}

// ParseTokenizer parses tokenizer.json bytes.
func ParseTokenizer(data []byte) (*Tokenizer, error) {
	var raw tokenizerJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse tokenizer.json: %w", err)
	}
	if raw.Normalizer == nil || raw.Normalizer.Type != "BertNormalizer" {
		return nil, fmt.Errorf("unsupported tokenizer normalizer %q; expected BertNormalizer", normalizerName(raw.Normalizer))
	}
	if !isBertPreTokenizer(raw.PreTokenizer) {
		return nil, fmt.Errorf("unsupported tokenizer pre-tokenizer; expected BertPreTokenizer")
	}
	if raw.Model.Type != "WordPiece" {
		return nil, fmt.Errorf("unsupported tokenizer model %q; expected WordPiece", raw.Model.Type)
	}
	if len(raw.Model.Vocab) == 0 {
		return nil, fmt.Errorf("tokenizer.json has an empty vocabulary")
	}

	unkID, ok := raw.Model.Vocab[raw.Model.UnkToken]
	if !ok {
		return nil, fmt.Errorf("unknown token %q is not in the vocabulary", raw.Model.UnkToken)
	}

	strip := raw.Normalizer.Lowercase
	if raw.Normalizer.StripAccents != nil {
		strip = *raw.Normalizer.StripAccents
	}
	maxChars := raw.Model.MaxInputCharsPerWord
	if maxChars <= 0 {
		maxChars = 100
	}
	cont := raw.Model.ContinuingSubwordPrefix
	if cont == "" {
		cont = "##"
	}

	vocab := make(map[string]int32, len(raw.Model.Vocab))
	for token, id := range raw.Model.Vocab {
		vocab[token] = int32(id)
	}

	added := make([]addedToken, 0, len(raw.AddedTokens))
	for _, t := range raw.AddedTokens {
		if t.Content == "" || t.Normalized || t.SingleWord || t.Lstrip || t.Rstrip {
			continue
		}
		added = append(added, addedToken{content: t.Content, id: int32(t.ID)})
	}
	sort.SliceStable(added, func(i, j int) bool {
		return len(added[i].content) > len(added[j].content)
	})

	return &Tokenizer{
		vocab:         vocab,
		unkID:         int32(unkID),
		maxChars:      maxChars,
		contPrefix:    cont,
		lowercase:     raw.Normalizer.Lowercase,
		stripAccents:  strip,
		cleanText:     raw.Normalizer.CleanText,
		handleChinese: raw.Normalizer.HandleChineseChars,
		added:         added,
	}, nil
}

func (t *Tokenizer) vocabSize() int {
	maxID := 0
	for _, id := range t.vocab {
		if int(id) > maxID {
			maxID = int(id)
		}
	}
	return maxID + 1
}

func normalizerName(n *normalizerJSON) string {
	if n == nil {
		return "<nil>"
	}
	return n.Type
}

func isBertPreTokenizer(p *preTokenizerJSON) bool {
	if p == nil {
		return false
	}
	switch p.Type {
	case "BertPreTokenizer":
		return true
	case "Sequence":
		for _, child := range p.PreTokenizers {
			if child.Type == "FixedLength" {
				continue
			}
			if child.Type != "BertPreTokenizer" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// Tokenize returns token IDs. Unknown tokens are included as the tokenizer's
// unk id; callers that pool embeddings should drop them.
func (t *Tokenizer) Tokenize(text string) []int32 {
	if len(t.added) == 0 {
		return t.tokenizeSpan(text)
	}

	var ids []int32
	for text != "" {
		index, token := t.findAdded(text)
		if index < 0 {
			ids = append(ids, t.tokenizeSpan(text)...)
			break
		}
		ids = append(ids, t.tokenizeSpan(text[:index])...)
		ids = append(ids, token.id)
		text = text[index+len(token.content):]
	}
	return ids
}

func (t *Tokenizer) findAdded(text string) (int, addedToken) {
	best := -1
	var bestToken addedToken
	for _, token := range t.added {
		index := strings.Index(text, token.content)
		if index < 0 {
			continue
		}
		if best < 0 || index < best || (index == best && len(token.content) > len(bestToken.content)) {
			best = index
			bestToken = token
		}
	}
	return best, bestToken
}

func (t *Tokenizer) tokenizeSpan(text string) []int32 {
	normalized := t.normalize(text)
	var ids []int32
	for _, word := range preTokenize(normalized) {
		ids = append(ids, t.wordIDs(word)...)
	}
	return ids
}

func (t *Tokenizer) normalize(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if t.cleanText {
			switch {
			case r == '\t' || r == '\n' || r == '\r':
				b.WriteByte(' ')
				continue
			case r == 0 || r == '\uFFFD' || unicode.IsControl(r):
				continue
			case unicode.IsSpace(r):
				b.WriteByte(' ')
				continue
			}
		}
		if t.handleChinese && isChinese(r) {
			b.WriteByte(' ')
			b.WriteRune(r)
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}

	out := b.String()
	if t.stripAccents {
		out = removeNonspacingMarks(out)
	}
	if t.lowercase {
		out = strings.ToLower(out)
	}
	return out
}

func removeNonspacingMarks(text string) string {
	decomposed := norm.NFD.String(text)
	var b strings.Builder
	b.Grow(len(decomposed))
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func preTokenize(text string) []string {
	words := make([]string, 0, 16)
	start := -1
	for i, r := range text {
		switch {
		case unicode.IsSpace(r):
			if start >= 0 {
				words = append(words, text[start:i])
				start = -1
			}
		case isPunctuation(r):
			if start >= 0 {
				words = append(words, text[start:i])
				start = -1
			}
			words = append(words, string(r))
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		words = append(words, text[start:])
	}
	return words
}

func isPunctuation(r rune) bool {
	if r < utf8.RuneSelf {
		return r >= '!' && r <= '/' ||
			r >= ':' && r <= '@' ||
			r >= '[' && r <= '`' ||
			r >= '{' && r <= '~'
	}
	return unicode.IsPunct(r)
}

func isChinese(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF ||
		r >= 0x3400 && r <= 0x4DBF ||
		r >= 0x20000 && r <= 0x2A6DF ||
		r >= 0x2A700 && r <= 0x2B73F ||
		r >= 0x2B740 && r <= 0x2B81F ||
		r >= 0x2B920 && r <= 0x2CEAF ||
		r >= 0xF900 && r <= 0xFAFF ||
		r >= 0x2F800 && r <= 0x2FA1F
}

func (t *Tokenizer) wordIDs(word string) []int32 {
	if word == "" {
		return nil
	}
	if utf8.RuneCountInString(word) > t.maxChars {
		return []int32{t.unkID}
	}

	ids := make([]int32, 0, 4)
	start := 0
	for start < len(word) {
		end := len(word)
		found := int32(-1)
		for end > start {
			piece := word[start:end]
			if start > 0 {
				piece = t.contPrefix + piece
			}
			if id, ok := t.vocab[piece]; ok {
				found = id
				break
			}
			_, size := utf8.DecodeLastRuneInString(word[:end])
			end -= size
		}
		if found < 0 {
			return []int32{t.unkID}
		}
		ids = append(ids, found)
		start = end
	}
	return ids
}
