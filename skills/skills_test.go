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
	want := []string{"wow-crafting-advisor", "wow-deal-hunter", "wow-faire-prep", "wow-material-shopper"}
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
