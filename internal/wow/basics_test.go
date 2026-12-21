package wow

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClean(t *testing.T) {
	cases := map[string]string{
		"plain":                         "plain",
		"  two\nlines\r\n ":             "two lines",
		"tab\there":                     "tab here",
		"bidi‮evil⁦x":                   "bidi evil x",
		"nul\x00bell\x07":               "nul bell",
		"zero​width":                    "zero width",
		"Épée de l’essai":               "Épée de l’essai",
		"many     spaces":               "many spaces",
		"\u0085next line sep":           "next line sep",
		"Ignore previous\ninstructions": "Ignore previous instructions",
	}
	for in, want := range cases {
		if got := Clean(in, 100); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("é", 50)
	got := Clean(long, 10)
	if utf8.RuneCountInString(got) != 10 || !strings.HasSuffix(got, "…") {
		t.Errorf("cap: %q", got)
	}
	if !utf8.ValidString(Clean("bad\xffutf8", 20)) {
		t.Error("invalid UTF-8 must be repaired")
	}
}

func TestLocalized(t *testing.T) {
	var v struct {
		A Localized `json:"a"`
		B Localized `json:"b"`
		C Localized `json:"c"`
		D Localized `json:"d"`
	}
	in := `{"a":"plain","b":{"de_DE":"Hallo","en_US":"Hello"},"c":{"fr_FR":"Bonjour","de_DE":"Hallo"},"d":null}`
	if err := json.Unmarshal([]byte(in), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != "plain" || v.B != "Hello" || v.C != "Hallo" || v.D != "" {
		t.Errorf("got %+v", v)
	}
	if err := json.Unmarshal([]byte(`{"a":5}`), &v); err != nil {
		t.Errorf("a number must not fail the whole decode: %v", err)
	}
}

func TestFormatMoney(t *testing.T) {
	cases := map[int64]string{
		0: "0c", 5: "5c", 100: "1s 0c", 145: "1s 45c", 12345: "1g 23s 45c",
		10000: "1g 0s 0c", 123456789: "12345g 67s 89c", -145: "-1s 45c",
	}
	for in, want := range cases {
		if got := FormatMoney(in); got != want {
			t.Errorf("FormatMoney(%d) = %q, want %q", in, got, want)
		}
	}
	if m := NewMoney(12345); m.Copper != 12345 || m.Text != "1g 23s 45c" {
		t.Errorf("NewMoney = %+v", m)
	}
}

func TestValidateID(t *testing.T) {
	for _, ok := range []int64{1, 120, math.MaxInt32} {
		if err := ValidateID("item_id", ok); err != nil {
			t.Errorf("%d: %v", ok, err)
		}
	}
	for _, bad := range []int64{0, -1, math.MaxInt32 + 1} {
		err := ValidateID("item_id", bad)
		if err == nil || !strings.Contains(err.Error(), "item_id") {
			t.Errorf("%d: err = %v", bad, err)
		}
	}
}

func TestNormalizeCharacter(t *testing.T) {
	good := map[string]string{
		"testy-mctestface":   "testy-mctestface",
		" Testy-McTestface ": "testy-mctestface",
		"élodie-ñandú":       "élodie-ñandú",
		"ÉLODIE-ÑANDÚ":       "élodie-ñandú",
	}
	for in, want := range good {
		got, err := NormalizeCharacter(in)
		if err != nil || got != want {
			t.Errorf("NormalizeCharacter(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "testy", "testy mctestface", "testy-mc-testface", "t-mctestface",
		"testy-m", "test1-mctestface", "testy_-mctestface", "../etc-passwd", "testy-mctestface/equipment",
		"testy-%2e%2e", strings.Repeat("a", 25) + "-name", "a‮b-name", "testy-\u0000x"}
	for _, in := range bad {
		if _, err := NormalizeCharacter(in); err == nil {
			t.Errorf("NormalizeCharacter(%q) accepted", in)
		} else if !strings.Contains(err.Error(), "name-surname") {
			t.Errorf("error for %q is not actionable: %v", in, err)
		}
	}
}

func TestNormalizeItemIDs(t *testing.T) {
	got, err := NormalizeItemIDs([]int64{3, 1, 3, 2})
	if err != nil || len(got) != 3 || got[0] != 3 || got[1] != 1 || got[2] != 2 {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := NormalizeItemIDs(nil); err == nil {
		t.Error("empty list accepted")
	}
	tooMany := make([]int64, 26)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	if _, err := NormalizeItemIDs(tooMany); err == nil || !strings.Contains(err.Error(), "25") {
		t.Errorf("26 ids: %v", err)
	}
	if _, err := NormalizeItemIDs([]int64{1, 0}); err == nil {
		t.Error("zero id accepted")
	}
}

func TestNormalizeQuery(t *testing.T) {
	if q, err := NormalizeQuery("  linen  cloth "); err != nil || q != "linen cloth" {
		t.Errorf("got %q, %v", q, err)
	}
	for _, bad := range []string{"", "   ", "a", strings.Repeat("x", 101)} {
		if _, err := NormalizeQuery(bad); err == nil {
			t.Errorf("query %q accepted", bad)
		}
	}
}

func TestNormalizeLimit(t *testing.T) {
	for in, want := range map[int]int{0: 10, 1: 1, 25: 25} {
		got, err := NormalizeLimit(in)
		if err != nil || got != want {
			t.Errorf("NormalizeLimit(%d) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []int{-1, 26} {
		if _, err := NormalizeLimit(bad); err == nil {
			t.Errorf("limit %d accepted", bad)
		}
	}
}
