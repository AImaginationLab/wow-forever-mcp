package blizzard

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/secret"
)

const (
	tID     = "unit-test-id"
	tSecret = "unit-test-secret-ABC123"
)

// harness is a TLS fake of the token and API hosts on one test server.
type harness struct {
	t         *testing.T
	srv       *httptest.Server
	tokens    atomic.Int32 // token requests served
	mu        sync.Mutex
	api       map[string]http.HandlerFunc // by path
	hits      map[string]int
	logs      *bytes.Buffer
	sleeps    []time.Duration
	tokenFail int           // status to answer token requests with, 0 = OK
	tokenGate chan struct{} // when set, token requests wait for it to close
}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, api: map[string]http.HandlerFunc{}, hits: map[string]int{}, logs: &bytes.Buffer{}}
	h.srv = httptest.NewTLSServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) currentToken() string {
	return "tok-" + string(rune('A'+h.tokens.Load()))
}

func (h *harness) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/token" {
		h.serveToken(w, r)
		return
	}
	h.mu.Lock()
	h.hits[r.URL.Path]++
	fn := h.api[r.URL.Path]
	h.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+h.currentToken() {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if fn == nil {
		http.NotFound(w, r)
		return
	}
	fn(w, r)
}

func (h *harness) serveToken(w http.ResponseWriter, r *http.Request) {
	id, sec, ok := r.BasicAuth()
	if r.Method != http.MethodPost || !ok || id != tID || sec != tSecret {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "client_credentials" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if h.tokenGate != nil {
		<-h.tokenGate
	}
	if h.tokenFail != 0 {
		w.WriteHeader(h.tokenFail)
		_, _ = w.Write([]byte(`{"error":"echo ` + tSecret + `"}`))
		return
	}
	h.tokens.Add(1)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"access_token":"` + h.currentToken() + `","token_type":"bearer","expires_in":86399}`))
}

func (h *harness) handle(path string, fn http.HandlerFunc) {
	h.mu.Lock()
	h.api[path] = fn
	h.mu.Unlock()
}

func (h *harness) hitCount(path string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hits[path]
}

func (h *harness) client(perSecond, perHour int) *Client {
	h.t.Helper()
	logger := slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c, err := New(Options{
		ClientID:     tID,
		ClientSecret: secret.New(tSecret),
		Endpoints:    Endpoints{TokenURL: h.srv.URL + "/token", APIBase: h.srv.URL},
		PerSecond:    perSecond,
		PerHour:      perHour,
		Logger:       logger,
		HTTPClient:   h.srv.Client(),
	})
	if err != nil {
		h.t.Fatalf("New: %v", err)
	}
	var mu sync.Mutex
	c.sleep = func(_ context.Context, d time.Duration) error {
		mu.Lock()
		h.sleeps = append(h.sleeps, d)
		mu.Unlock()
		return nil
	}
	c.jitter = func(time.Duration) time.Duration { return 0 }
	return c
}

// assertNoLeak fails if any text contains the secret, a token or an auth header.
func (h *harness) assertNoLeak(texts ...string) {
	h.t.Helper()
	texts = append(texts, h.logs.String())
	for _, s := range texts {
		for _, bad := range []string{tSecret, "tok-A", "tok-B", "tok-C", "Authorization", "Bearer "} {
			if strings.Contains(s, bad) {
				h.t.Errorf("leaked %q in %q", bad, s)
			}
		}
	}
}

func jsonOK(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

// sequence answers with each handler in turn, repeating the last.
func sequence(fns ...http.HandlerFunc) http.HandlerFunc {
	var n atomic.Int32
	return func(w http.ResponseWriter, r *http.Request) {
		i := int(n.Add(1)) - 1
		fns[min(i, len(fns)-1)](w, r)
	}
}
