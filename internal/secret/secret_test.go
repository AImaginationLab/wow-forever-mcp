package secret

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const raw = "s3cr3t-value-123"

func TestSecretRedacts(t *testing.T) {
	s := New(raw)
	if s.Reveal() != raw {
		t.Fatal("Reveal must return the value")
	}
	j, _ := json.Marshal(struct{ S Secret }{s})
	var b strings.Builder
	slog.New(slog.NewJSONHandler(&b, nil)).Info("x", "s", s)
	outs := []string{
		s.String(), s.GoString(), fmt.Sprintf("%v %+v %#v %s %q", s, s, s, s, s),
		fmt.Sprintf("%+v", struct{ S Secret }{s}), string(j), b.String(),
	}
	for _, o := range outs {
		if strings.Contains(o, raw) {
			t.Errorf("secret leaked in %q", o)
		}
	}
	if New("").IsZero() != true || s.IsZero() {
		t.Error("IsZero wrong")
	}
}

func TestScrubber(t *testing.T) {
	sc := NewScrubber()
	sc.Add("tok-abc-123")
	sc.Add("") // ignored
	in := "get failed: Authorization: Bearer tok-abc-123 and basic Zm9vOmJhcg== and " + raw
	sc.Add(raw)
	out := sc.Scrub(in)
	for _, bad := range []string{"tok-abc-123", "Zm9vOmJhcg==", raw} {
		if strings.Contains(out, bad) {
			t.Errorf("scrubbed output still has %q: %q", bad, out)
		}
	}
	if !strings.Contains(out, "get failed") {
		t.Errorf("scrub removed too much: %q", out)
	}
}

func TestScrubError(t *testing.T) {
	sc := NewScrubber()
	sc.Add("tok-xyz")
	base := errors.New("boom tok-xyz")
	err := sc.Error(base)
	if strings.Contains(err.Error(), "tok-xyz") {
		t.Errorf("error not scrubbed: %v", err)
	}
	if errors.Unwrap(err) != nil {
		t.Error("scrubbed error must not expose the raw cause through Unwrap")
	}
	if sc.Error(nil) != nil {
		t.Error("nil in, nil out")
	}
}

func TestScrubberRemove(t *testing.T) {
	sc := NewScrubber()
	sc.Add("old-token")
	sc.Remove("old-token")
	sc.Add("new-token")
	if got := sc.Scrub("old-token new-token"); got != "old-token [REDACTED]" {
		t.Errorf("got %q", got)
	}
}

// An unexported Secret field is printed by reflection, without its methods:
// it must show an address, never the value.
func TestSecretInUnexportedField(t *testing.T) {
	type holder struct {
		name string
		s    Secret
	}
	h := holder{name: "x", s: New(raw)}
	var b strings.Builder
	slog.New(slog.NewJSONHandler(&b, nil)).Info("x", "h", h, "p", &h)
	var t2 strings.Builder
	slog.New(slog.NewTextHandler(&t2, nil)).Info("x", "h", h)
	for _, o := range []string{fmt.Sprintf("%v", h), fmt.Sprintf("%+v", h), fmt.Sprintf("%#v", h), fmt.Sprintf("%+v", &h), b.String(), t2.String()} {
		if strings.Contains(o, raw) {
			t.Errorf("secret leaked in %q", o)
		}
	}
	var zero Secret
	if !zero.IsZero() || zero.Reveal() != "" || !New("").IsZero() {
		t.Error("zero values")
	}
}
