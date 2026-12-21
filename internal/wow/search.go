package wow

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// searchPage is how many results one search request asks for; they are
// ranked locally before the caller's limit applies.
const searchPage = 100

// Search ranks, best first.
const (
	rankExact    = iota // the whole name, ignoring case
	rankPrefix          // the name starts with the query
	rankAllWords        // every query word is a word of the name
	rankOther
)

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// searchRank grades how well name matches a normalized query.
func searchRank(query, name string) int {
	q, n := strings.ToLower(query), strings.ToLower(name)
	switch {
	case n == q:
		return rankExact
	case strings.HasPrefix(n, q):
		return rankPrefix
	}
	have := map[string]bool{}
	for _, w := range words(n) {
		have[w] = true
	}
	for _, w := range words(q) {
		if !have[w] {
			return rankOther
		}
	}
	return rankAllWords
}

// rankSearch orders hits by rank, then by id, and keeps limit of them.
func rankSearch(query string, hits []ItemSummary, limit int) []ItemSummary {
	slices.SortStableFunc(hits, func(a, b ItemSummary) int {
		return cmp.Or(cmp.Compare(searchRank(query, a.Name), searchRank(query, b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return hits[:min(limit, len(hits))]
}
