package wow

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Input limits.
const (
	MaxID          = math.MaxInt32
	MaxItemIDs     = 25
	MaxSearch      = 25
	DefaultSearch  = 10
	MaxQueryRunes  = 100
	MaxCharacter   = 49 // 24 + "-" + 24 letters
	DefaultRuleset = 1
)

// ValidateID checks a numeric id: positive and within int32.
func ValidateID(name string, v int64) error {
	if v < 1 || v > MaxID {
		return fmt.Errorf("%s must be a positive whole number no larger than %d (got %d)", name, MaxID, v)
	}
	return nil
}

// CharacterPattern is the character slug: two parts of 2-24 letters
// (accented letters included) joined by a hyphen.
const CharacterPattern = `^\p{L}{2,24}-\p{L}{2,24}$`

// CharacterSchemaPattern is the looser, portable pattern for the input
// schema: \p{L} is not understood by every JSON Schema validator, so the
// schema only checks the shape (two parts, no spaces or extra hyphens) and
// NormalizeCharacter applies CharacterPattern with an actionable message.
const CharacterSchemaPattern = `^[^-\s]{2,24}-[^-\s]{2,24}$`

// MaxProfitCopper caps min_profit_copper (1 billion gold).
const MaxProfitCopper int64 = 10_000_000_000_000

var characterPattern = regexp.MustCompile(CharacterPattern)

// NormalizeCharacter trims and lowercases a character slug and checks it is
// exactly two parts of 2-24 letters (accented letters allowed) joined by "-".
func NormalizeCharacter(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if utf8.RuneCountInString(s) > MaxCharacter || !characterPattern.MatchString(s) {
		return "", fmt.Errorf(`character must be the name and surname joined by a hyphen, as name-surname (for example "testy-mctestface"): two parts of 2-24 letters each, no spaces, digits or realm (WoW Forever characters have no realm)`)
	}
	return s, nil
}

// NormalizeItemIDs checks 1..MaxItemIDs valid ids and drops duplicates,
// keeping the first occurrence.
func NormalizeItemIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 || len(ids) > MaxItemIDs {
		return nil, fmt.Errorf("item_ids must hold 1 to %d item ids (got %d); split longer lists into several calls", MaxItemIDs, len(ids))
	}
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if err := ValidateID("each item id", id); err != nil {
			return nil, err
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

// NormalizeQuery cleans a search query and checks its length.
func NormalizeQuery(q string) (string, error) {
	q = Clean(q, 0)
	if n := utf8.RuneCountInString(q); n < 2 || n > MaxQueryRunes {
		return "", fmt.Errorf("query must be 2 to %d characters of an item name, e.g. \"linen cloth\"", MaxQueryRunes)
	}
	return q, nil
}

// NormalizeLimit applies the default search limit and checks the range.
func NormalizeLimit(n int) (int, error) {
	if n == 0 {
		return DefaultSearch, nil
	}
	if n < 1 || n > MaxSearch {
		return 0, fmt.Errorf("limit must be between 1 and %d (got %d)", MaxSearch, n)
	}
	return n, nil
}
