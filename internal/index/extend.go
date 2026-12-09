package index

import "fmt"

// Extend returns a copy of base with entries added to the searchable table.
//
// Extra entries replace base entries whose command is the same after command
// normalization, so a project recipe can override a built-in recipe that runs
// the same command. When m is non-nil, extra entries are embedded with the
// same model as the base index. A nil m adds only lexical entries, which is
// enough for --lexical searches.
func Extend(base *Index, entries []Entry, m Embedder) (*Index, error) {
	if base == nil {
		return nil, fmt.Errorf("extend index: nil index")
	}
	if len(entries) == 0 {
		return base, nil
	}
	if m != nil && m.Dim() != base.Dim {
		return nil, fmt.Errorf("extend index: model dimension %d, index dimension %d", m.Dim(), base.Dim)
	}

	extra := dedupeLast(entries)
	replace := make(map[string]bool, len(extra))
	baseByKey := make(map[string]Entry, base.Count())
	for _, entry := range base.Entries {
		baseByKey[commandKey(entry.Command)] = entry
	}
	for i, entry := range extra {
		if previous, ok := baseByKey[commandKey(entry.Command)]; ok {
			extra[i] = mergeEntryMetadata(entry, previous)
		}
	}
	for _, entry := range extra {
		replace[commandKey(entry.Command)] = true
	}

	baseSize, err := indexSize(base.Count(), base.Dim)
	if err != nil {
		return nil, fmt.Errorf("extend index: %w", err)
	}
	hasVectors := len(base.Vectors) == baseSize && len(base.Scales) == base.Count()
	if m != nil && !hasVectors {
		return nil, fmt.Errorf("extend index: base index has no vectors")
	}

	out := *base
	out.Entries = make([]Entry, 0, base.Count()+len(extra))
	if hasVectors {
		out.Vectors = make([]int8, 0, (base.Count()+len(extra))*base.Dim)
		out.Scales = make([]float32, 0, base.Count()+len(extra))
	} else {
		out.Vectors = nil
		out.Scales = nil
	}

	for i, entry := range base.Entries {
		if replace[commandKey(entry.Command)] {
			continue
		}
		out.Entries = append(out.Entries, entry)
		if hasVectors {
			out.Vectors = append(out.Vectors, base.Vectors[i*base.Dim:(i+1)*base.Dim]...)
			out.Scales = append(out.Scales, base.Scales[i])
		}
	}

	vec := make([]float32, base.Dim)
	for _, entry := range extra {
		out.Entries = append(out.Entries, entry)
		if !hasVectors {
			continue
		}
		if m == nil {
			// A metadata-only index is used for lexical search. Keep the entry
			// shape valid without spending time on an embedding nobody reads.
			out.Vectors = append(out.Vectors, make([]int8, base.Dim)...)
			out.Scales = append(out.Scales, 1)
			continue
		}
		m.EmbedInto(embeddingText(entry), vec)
		normalize(vec)
		q, scale := quantize(vec)
		out.Vectors = append(out.Vectors, q...)
		out.Scales = append(out.Scales, scale)
	}
	return &out, nil
}

// dedupeLast removes duplicate commands from entries, keeping the last one so
// the more specific source wins. Order follows the first occurrence.
func dedupeLast(entries []Entry) []Entry {
	out := make([]Entry, 0, len(entries))
	positions := make(map[string]int, len(entries))
	for _, entry := range entries {
		key := commandKey(entry.Command)
		if key == "" {
			continue
		}
		if position, ok := positions[key]; ok {
			// Keep the later entry's presentation, as before, while carrying
			// forward applicability and provenance from the earlier duplicate.
			out[position] = mergeEntryMetadata(entry, out[position])
			continue
		}
		positions[key] = len(out)
		out = append(out, entry)
	}
	return out
}
