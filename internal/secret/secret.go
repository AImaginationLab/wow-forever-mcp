// Package secret holds sensitive strings so that they never print, and scrubs
// them (and any Bearer or Basic credential) out of text and errors.
package secret

import (
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
)

// Redacted replaces sensitive text.
const Redacted = "[REDACTED]"

// Secret is a string that prints, logs and marshals as [REDACTED].
// Use Reveal only where the value must be sent to Blizzard.
//
// The value sits behind a pointer, so even reflection-based printing of an
// unexported Secret field (which cannot call its methods) shows an address.
type Secret struct{ p *string }

// New wraps a sensitive value.
func New(v string) Secret { return Secret{p: &v} }

// Reveal returns the raw value.
func (s Secret) Reveal() string {
	if s.p == nil {
		return ""
	}
	return *s.p
}

// IsZero reports whether the value is empty.
func (s Secret) IsZero() bool { return s.Reveal() == "" }

// String implements fmt.Stringer.
func (Secret) String() string { return Redacted }

// GoString implements fmt.GoStringer.
func (Secret) GoString() string { return Redacted }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue(Redacted) }

// MarshalJSON implements json.Marshaler.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + Redacted + `"`), nil }

// MarshalText implements encoding.TextMarshaler.
func (Secret) MarshalText() ([]byte, error) { return []byte(Redacted), nil }

var credentialPattern = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)

// Scrubber removes known secret values and Bearer/Basic credentials from text.
// It is safe for concurrent use.
type Scrubber struct {
	mu     sync.RWMutex
	values map[string]struct{}
}

// NewScrubber returns an empty scrubber.
func NewScrubber() *Scrubber { return &Scrubber{values: map[string]struct{}{}} }

// Add registers a value to remove. Empty values are ignored.
func (s *Scrubber) Add(v string) {
	if v == "" {
		return
	}
	s.mu.Lock()
	s.values[v] = struct{}{}
	s.mu.Unlock()
}

// Remove forgets a value, for example a replaced access token.
func (s *Scrubber) Remove(v string) {
	s.mu.Lock()
	delete(s.values, v)
	s.mu.Unlock()
}

// Scrub returns text with every registered value and credential redacted.
func (s *Scrubber) Scrub(text string) string {
	text = credentialPattern.ReplaceAllString(text, "$1 "+Redacted)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for v := range s.values {
		text = strings.ReplaceAll(text, v, Redacted)
	}
	return text
}

// Error returns a new error with a scrubbed message. The original error is
// deliberately not wrapped, so its raw text cannot be reached by Unwrap.
func (s *Scrubber) Error(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(s.Scrub(err.Error()))
}
