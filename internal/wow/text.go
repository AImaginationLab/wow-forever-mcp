package wow

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Length caps for untrusted text from the game.
const (
	maxName = 100
	maxText = 300
)

// Clean makes untrusted game text safe to hand to a model as data: it
// repairs invalid UTF-8, turns control, format (bidi, zero-width) and
// whitespace characters into single spaces, trims, and caps the length in
// runes (ending with "…" when cut).
func Clean(s string, maxRunes int) string {
	s = strings.ToValidUTF8(s, "�")
	var b strings.Builder
	pendingSpace := false
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			pendingSpace = true
			continue
		}
		if pendingSpace && b.Len() > 0 {
			b.WriteByte(' ')
		}
		pendingSpace = false
		b.WriteRune(r)
	}
	out := b.String()
	if maxRunes > 0 && utf8.RuneCountInString(out) > maxRunes {
		out = string([]rune(out)[:maxRunes-1]) + "…"
	}
	return out
}

// Localized decodes a Blizzard text field that is either a string or a map
// of locale to string (search results). It prefers en_US. Anything else
// decodes as empty rather than failing the whole response.
type Localized string

// UnmarshalJSON implements json.Unmarshaler.
func (l *Localized) UnmarshalJSON(b []byte) error {
	*l = ""
	var s string
	if json.Unmarshal(b, &s) == nil {
		*l = Localized(s)
		return nil
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	if v, ok := m["en_US"].(string); ok {
		*l = Localized(v)
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			*l = Localized(v)
			return nil
		}
	}
	return nil
}

// Name returns the text cleaned and capped as a name.
func (l Localized) Name() string { return Clean(string(l), maxName) }

// Text returns the text cleaned and capped as free text.
func (l Localized) Text() string { return Clean(string(l), maxText) }

// Money is an amount in copper with a readable form.
type Money struct {
	Copper int64  `json:"copper" jsonschema:"amount in copper (100 copper = 1 silver, 100 silver = 1 gold)"`
	Text   string `json:"text" jsonschema:"the same amount as gold, silver and copper, e.g. 1g 23s 45c"`
}

// NewMoney returns copper with its readable form.
func NewMoney(copper int64) Money { return Money{Copper: copper, Text: FormatMoney(copper)} }

// FormatMoney renders copper as "1g 23s 45c", dropping leading zero units.
func FormatMoney(copper int64) string {
	sign := ""
	if copper < 0 {
		sign, copper = "-", -copper
	}
	g, s, c := copper/10000, copper/100%100, copper%100
	switch {
	case g > 0:
		return fmt.Sprintf("%s%dg %ds %dc", sign, g, s, c)
	case s > 0:
		return fmt.Sprintf("%s%ds %dc", sign, s, c)
	}
	return fmt.Sprintf("%s%dc", sign, c)
}
