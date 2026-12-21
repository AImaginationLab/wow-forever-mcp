package blizzard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/flight"
	"github.com/AImaginationLab/wow-forever-mcp/internal/secret"
)

const tokenLimit = 64 << 10

// ErrCredentials means Blizzard refused the client id or secret.
var ErrCredentials = errors.New("Blizzard rejected the API credentials; check BLIZZARD_CLIENT_ID and BLIZZARD_CLIENT_SECRET (https://develop.battle.net/access/clients)")

// tokenSource gets OAuth client-credentials tokens and keeps the current one
// in memory only. It refreshes early, and on demand after a 401.
type tokenSource struct {
	url     string
	id      string
	secret  secret.Secret
	http    *http.Client
	limiter *limiter
	scrub   *secret.Scrubber
	now     func() time.Time

	refresh flight.Group[string] // one token request at a time, shared

	mu      sync.Mutex // guards tok and expires only; never held across I/O
	tok     secret.Secret
	expires time.Time
}

func (t *tokenSource) current() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.tok.IsZero() && t.now().Before(t.expires) {
		return t.tok.Reveal(), true
	}
	return "", false
}

// Token returns a valid access token, fetching one if needed. Concurrent
// callers share one fetch, and each stops waiting when its own ctx ends.
func (t *tokenSource) Token(ctx context.Context) (string, error) {
	if tok, ok := t.current(); ok {
		return tok, nil
	}
	return t.refresh.Do(ctx, "token", func(ctx context.Context) (string, error) {
		if tok, ok := t.current(); ok { // another fetch just finished
			return tok, nil
		}
		if err := t.limiter.Acquire(ctx); err != nil {
			return "", err
		}
		tok, ttl, err := t.fetch(ctx)
		if err != nil {
			return "", err
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		t.scrub.Remove(t.tok.Reveal())
		t.scrub.Add(tok)
		t.tok = secret.New(tok)
		// Refresh early: a tenth of the lifetime, at most five minutes.
		t.expires = t.now().Add(ttl - min(ttl/10, 5*time.Minute))
		return tok, nil
	})
}

// Invalidate drops tok if it is still the current token (after a 401).
func (t *tokenSource) Invalidate(tok string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tok.Reveal() == tok {
		t.tok = secret.Secret{}
	}
}

func (t *tokenSource) fetch(ctx context.Context) (string, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	form := url.Values{"grant_type": {"client_credentials"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, strings.NewReader(form))
	if err != nil {
		return "", 0, t.scrub.Error(err)
	}
	req.SetBasicAuth(t.id, t.secret.Reveal())
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := t.http.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("token request failed: %w", t.scrub.Error(err))
	}
	defer drainClose(resp.Body)
	switch {
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "", 0, ErrCredentials
	case resp.StatusCode != http.StatusOK:
		return "", 0, fmt.Errorf("token request failed: HTTP %d from the Battle.net OAuth service; try again later", resp.StatusCode)
	}
	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(limitReader(resp.Body, tokenLimit)).Decode(&body); err != nil || body.AccessToken == "" {
		return "", 0, errors.New("token request failed: unexpected response from the Battle.net OAuth service")
	}
	ttl := time.Duration(body.ExpiresIn) * time.Second
	if ttl <= 0 || ttl > 48*time.Hour {
		ttl = time.Hour
	}
	return body.AccessToken, ttl, nil
}
