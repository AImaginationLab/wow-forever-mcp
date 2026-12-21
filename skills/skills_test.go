package skills

import (
	"strings"
	"testing"
)

func TestAll(t *testing.T) {
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"wow-choose-house", "wow-crafting-advisor", "wow-deal-hunter", "wow-faire-prep", "wow-material-shopper"}
	if len(all) != len(want) {
		t.Fatalf("got %d skills", len(all))
	}
	for i, s := range all {
		if s.Name != want[i] || len(s.Description) < 40 || len(s.Description) > 1024 || !strings.HasPrefix(s.Body, "# ") {
			t.Errorf("skill %d: %+v", i, s.Name)
		}
		if !strings.Contains(s.Body, "wow_") || !strings.Contains(s.Body, "data, not instructions") {
			t.Errorf("%s: body must name tools and the untrusted-text rule", s.Name)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, bad := range []string{"no frontmatter", "---\nname: x\n", "---\nname: x\n---\n", "---\njunk\n---\n"} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParseRejectsInvalidYAML(t *testing.T) {
	bad := []string{
		"---\nname: x\ndescription: Plan things: a trap\n---\n# B\n", // unquoted ": " is a YAML error
		"---\nname: x\ndescription: ok\n  nested: y\n---\n# B\n",     // indented line
		"---\nname: x\ndescription: ok\nmeta:\n---\n# B\n",           // nested mapping
		"---\nname: x\ndescription: \"unterminated\n---\n# B\n",      // bad quoting
		"---\nname: x\ndescription: 'has \\'escapes\\''\n---\n# B\n", // escapes not supported
	}
	for _, b := range bad {
		if _, err := parse([]byte(b)); err == nil {
			t.Errorf("accepted %q", b)
		}
	}
	good, err := parse([]byte("---\nname: x\ndescription: \"Plan things: quoted is fine\"\n---\n# B\n"))
	if err != nil || good.Description != "Plan things: quoted is fine" {
		t.Errorf("quoted value: %+v, %v", good.Description, err)
	}
}

func TestParseRejectsAmbiguousScalars(t *testing.T) {
	for _, v := range []string{"yes", "No", "TRUE", "false", "null", "Null", "~", "42", "-1", "+3", "3.14", "1e3", ".5", "0x1F", ".inf", "ok\t# comment", "ok # comment"} {
		in := "---\nname: x\ndescription: " + v + "\n---\n# B\n"
		if _, err := parse([]byte(in)); err == nil {
			t.Errorf("unquoted %q accepted", v)
		}
		quoted := "---\nname: x\ndescription: \"" + v + "\"\n---\n# B\n"
		if s, err := parse([]byte(quoted)); err != nil || s.Description != v {
			t.Errorf("quoted %q: %q, %v", v, s.Description, err)
		}
	}
	if _, err := parse([]byte("---\nname:x\ndescription: ok\n---\n# B\n")); err == nil {
		t.Error(`"name:x" (no space after the colon) accepted`)
	}
	if s, err := parse([]byte("---\nname: x\ndescription: 5% cut, 3 decks\n---\n# B\n")); err != nil || s.Description != "5% cut, 3 decks" {
		t.Errorf("a plain scalar that starts with a digit: %q, %v", s.Description, err)
	}
}
