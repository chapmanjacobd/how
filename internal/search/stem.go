package search

import "strings"

// stem is a small English suffix stripper. BM25 only needs the same
// normalization on both sides of the comparison, not linguistic perfection.
func stem(word string) string {
	w := strings.ToLower(word)
	if len(w) <= 3 {
		return w
	}

	if strings.HasSuffix(w, "ies") && len(w) > 4 {
		w = w[:len(w)-3] + "y"
	} else if strings.HasSuffix(w, "sses") {
		w = w[:len(w)-2]
	} else if strings.HasSuffix(w, "s") && len(w) > 4 &&
		!strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is") {
		w = w[:len(w)-1]
	}

	if strings.HasSuffix(w, "ing") && len(w) > 4 {
		w = collapseDouble(w[:len(w)-3])
	} else if strings.HasSuffix(w, "ed") && len(w) > 4 {
		w = collapseDouble(w[:len(w)-2])
	}

	if strings.HasSuffix(w, "ly") && len(w) > 4 {
		w = w[:len(w)-2]
	}
	for _, suffix := range []string{"ation", "ment", "ness"} {
		if strings.HasSuffix(w, suffix) && len(w) > len(suffix)+3 {
			w = w[:len(w)-len(suffix)]
			break
		}
	}
	if strings.HasSuffix(w, "est") && len(w) > 4 {
		w = w[:len(w)-3]
	} else if strings.HasSuffix(w, "er") && len(w) > 4 {
		w = w[:len(w)-2]
	}

	if strings.HasSuffix(w, "y") && len(w) > 3 {
		w = w[:len(w)-1] + "i"
	}
	if strings.HasSuffix(w, "e") && len(w) > 3 {
		w = w[:len(w)-1]
	}
	return collapseDouble(w)
}

func collapseDouble(w string) string {
	if len(w) < 2 {
		return w
	}
	last := w[len(w)-1]
	if w[len(w)-2] == last && strings.ContainsRune("bdgklmnprt", rune(last)) {
		return w[:len(w)-1]
	}
	return w
}
