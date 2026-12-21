package blizzard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGetJSONHeadersAndQuery(t *testing.T) {
	h := newHarness(t)
	h.handle("/data/wow/item/7", func(w http.ResponseWriter, r *http.Request) {
		if ns := r.Header.Get("Battlenet-Namespace"); ns != "static-forever-us" {
			t.Errorf("namespace header = %q", ns)
		}
		if r.URL.Query().Get("locale") != "en_US" || r.URL.Query().Get("q") != "a b&c" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if strings.Contains(r.URL.RawQuery, "tok-") || r.URL.Query().Has("access_token") {
			t.Errorf("token in query: %q", r.URL.RawQuery)
		}
		jsonOK(`{"id":7}`)(w, r)
	})
	c := h.client(50, 1000)
	body, err := c.GetJSON(context.Background(), Request{Namespace: "static-forever-us", Path: "/data/wow/item/7", Query: url.Values{"q": {"a b&c"}}})
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"id":7}` {
		t.Errorf("body = %s", body)
	}
	h.assertNoLeak()
}

func TestTokenReusedAndRefreshedOn401(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", jsonOK(`{}`))
	c := h.client(50, 1000)
	ctx := context.Background()
	for range 3 {
		if _, err := c.GetJSON(ctx, Request{Namespace: "n", Path: "/a"}); err != nil {
			t.Fatal(err)
		}
	}
	if n := h.tokens.Load(); n != 1 {
		t.Errorf("token requests = %d, want 1", n)
	}
	h.tokens.Add(1) // the server rotates: the cached token is now stale
	if _, err := c.GetJSON(ctx, Request{Namespace: "n", Path: "/a"}); err != nil {
		t.Fatalf("after rotation: %v", err)
	}
	if n := h.tokens.Load(); n != 3 {
		t.Errorf("token requests = %d, want 3 (one refresh)", n)
	}
}

func TestRepeated401Fails(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", status(http.StatusUnauthorized))
	c := h.client(50, 1000)
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 401 {
		t.Fatalf("err = %v, want StatusError 401", err)
	}
	if h.hitCount("/a") != 2 {
		t.Errorf("hits = %d, want 2", h.hitCount("/a"))
	}
}

func TestNotFoundNoRetry(t *testing.T) {
	h := newHarness(t)
	c := h.client(50, 1000)
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/missing"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if h.hitCount("/missing") != 1 {
		t.Errorf("hits = %d, want 1", h.hitCount("/missing"))
	}
}

func TestRetries5xxThenSucceeds(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", sequence(status(503), status(500), jsonOK(`{"ok":1}`)))
	c := h.client(50, 1000)
	if _, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"}); err != nil {
		t.Fatal(err)
	}
	if len(h.sleeps) != 2 || h.sleeps[0] >= h.sleeps[1] {
		t.Errorf("backoff sleeps = %v, want two growing delays", h.sleeps)
	}
}

func TestRetriesAtMostTwice(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", status(502))
	c := h.client(50, 1000)
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 502 {
		t.Fatalf("err = %v", err)
	}
	if n := h.hitCount("/a"); n != 3 {
		t.Errorf("attempts = %d, want 3", n)
	}
}

func TestNoRetryOn4xx(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", status(400))
	c := h.client(50, 1000)
	if _, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"}); err == nil {
		t.Fatal("want error")
	}
	if n := h.hitCount("/a"); n != 1 {
		t.Errorf("attempts = %d, want 1", n)
	}
}

func TestRetryAfterHonoured(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", sequence(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(429)
	}, jsonOK(`{}`)))
	c := h.client(50, 1000)
	if _, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"}); err != nil {
		t.Fatal(err)
	}
	if len(h.sleeps) != 1 || h.sleeps[0] != 3*time.Second {
		t.Errorf("sleeps = %v, want [3s]", h.sleeps)
	}
}

func TestRetryAfterTooLongFails(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "600")
		w.WriteHeader(429)
	})
	c := h.client(50, 1000)
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("err = %v, want a 429 error", err)
	}
	if len(h.sleeps) != 0 || h.hitCount("/a") != 1 {
		t.Errorf("should fail at once: sleeps=%v hits=%d", h.sleeps, h.hitCount("/a"))
	}
}

func TestRedirectRefused(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.invalid/steal", http.StatusFound)
	})
	c := h.client(50, 1000)
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("err = %v, want redirect refusal", err)
	}
	h.assertNoLeak(err.Error())
}

func TestUnsafePathsRejected(t *testing.T) {
	h := newHarness(t)
	c := h.client(50, 1000)
	for _, p := range []string{"", "data", "//evil.example/x", "/a/../b", "/a?x=1", "/a#f", `/a\b`, "/a/%2e%2e/b"} {
		if _, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: p}); err == nil {
			t.Errorf("path %q accepted", p)
		}
	}
}

func TestBodySizeCap(t *testing.T) {
	h := newHarness(t)
	h.handle("/big", jsonOK(`"`+strings.Repeat("x", 4096)+`"`))
	c := h.client(50, 1000)
	c.jsonLimit = 1024
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/big"})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestCacheAndSingleflight(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.handle("/slow", func(w http.ResponseWriter, r *http.Request) {
		<-release
		jsonOK(`{"v":1}`)(w, r)
	})
	c := h.client(50, 1000)
	req := Request{Namespace: "n", Path: "/slow", TTL: time.Hour}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.GetJSON(context.Background(), req); err != nil {
				t.Error(err)
			}
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if _, err := c.GetJSON(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if n := h.hitCount("/slow"); n != 1 {
		t.Errorf("HTTP calls = %d, want 1 (singleflight + cache)", n)
	}
}

func TestHourlyBudgetCountsTokenRequest(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", jsonOK(`{}`))
	c := h.client(50, 2)
	ctx := context.Background()
	if _, err := c.GetJSON(ctx, Request{Namespace: "n", Path: "/a"}); err != nil {
		t.Fatal(err) // one token request + one API request
	}
	_, err := c.GetJSON(ctx, Request{Namespace: "n", Path: "/a"})
	var be *BudgetError
	if !errors.As(err, &be) {
		t.Fatalf("err = %v, want BudgetError", err)
	}
}

func TestTokenFailureIsClearAndScrubbed(t *testing.T) {
	h := newHarness(t)
	h.tokenFail = http.StatusUnauthorized
	c := h.client(50, 1000)
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	if err == nil || !strings.Contains(err.Error(), "BLIZZARD_CLIENT_SECRET") {
		t.Fatalf("err = %v, want credentials hint", err)
	}
	h.tokenFail = http.StatusServiceUnavailable
	_, err2 := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	if err2 == nil {
		t.Fatal("want error")
	}
	h.assertNoLeak(err.Error(), err2.Error())
}

func TestWrongCredentials(t *testing.T) {
	h := newHarness(t)
	c := h.client(50, 1000)
	c.tokens.id = "someone-else"
	_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
	if err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("err = %v", err)
	}
}

func TestGetStreamConditional(t *testing.T) {
	h := newHarness(t)
	const lm = "Sat, 19 Dec 2026 10:00:00 GMT"
	h.handle("/auctions", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Modified-Since") == lm {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", lm)
		jsonOK(`{"auctions":[]}`)(w, r)
	})
	c := h.client(50, 1000)
	ctx := context.Background()
	var got string
	gotLM, notMod, err := c.GetStream(ctx, Request{Namespace: "n", Path: "/auctions"}, "", func(r io.Reader) error {
		b, err := io.ReadAll(r)
		got = string(b)
		return err
	})
	if err != nil || notMod || gotLM != lm || got != `{"auctions":[]}` {
		t.Fatalf("first: lm=%q notMod=%v err=%v body=%q", gotLM, notMod, err, got)
	}
	called := false
	_, notMod, err = c.GetStream(ctx, Request{Namespace: "n", Path: "/auctions"}, lm, func(io.Reader) error {
		called = true
		return nil
	})
	if err != nil || !notMod || called {
		t.Fatalf("second: notMod=%v err=%v called=%v", notMod, err, called)
	}
}

func TestNewValidatesEndpoints(t *testing.T) {
	for _, ep := range []Endpoints{
		{TokenURL: "http://oauth.battle.net/token", APIBase: "https://us.api.blizzard.com"},
		{TokenURL: "https://oauth.battle.net/token", APIBase: "http://us.api.blizzard.com"},
		{TokenURL: "https://oauth.battle.net/token", APIBase: "https://user:pw@us.api.blizzard.com"},
		{TokenURL: "", APIBase: ""},
	} {
		if _, err := New(Options{ClientID: "x", Endpoints: ep, PerSecond: 1, PerHour: 1}); err == nil {
			t.Errorf("endpoints %+v accepted", ep)
		}
	}
	for _, region := range []string{"us", "eu"} {
		ep, err := RegionEndpoints(region)
		if err != nil || ep.APIBase != "https://"+region+".api.blizzard.com" || ep.TokenURL != "https://oauth.battle.net/token" {
			t.Errorf("RegionEndpoints(%s) = %+v, %v", region, ep, err)
		}
	}
	if _, err := RegionEndpoints("cn"); err == nil {
		t.Error("unknown region accepted")
	}
}

func TestGuardBlocksOtherHosts(t *testing.T) {
	g := &guardTransport{base: http.DefaultTransport, hosts: map[string]bool{"us.api.blizzard.com": true}}
	for _, raw := range []string{"https://169.254.169.254/latest", "http://us.api.blizzard.com/x", "https://evil.example/x"} {
		req, _ := http.NewRequest(http.MethodGet, raw, nil)
		if _, err := g.RoundTrip(req); err == nil {
			t.Errorf("%s allowed", raw)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{
		"":                               0,
		"5":                              5 * time.Second,
		"-3":                             0,
		"junk":                           0,
		"99999999999999999":              time.Hour, // clamped, never overflows
		"Sun, 20 Dec 2026 10:00:30 GMT":  30 * time.Second,
		"Sunday, 20-Dec-26 10:01:00 GMT": time.Minute,      // RFC 850
		"Sun Dec 20 10:00:10 2026":       10 * time.Second, // ANSI C
		"Sun, 20 Dec 2026 09:00:00 GMT":  0,
	}
	for in, want := range cases {
		if got := parseRetryAfter(in, now); got != want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestHugeRetryAfterFailsInsteadOfSpinning(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "99999999999999999")
		w.WriteHeader(429)
	})
	c := h.client(50, 1000)
	if _, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"}); err == nil {
		t.Fatal("want error")
	}
	if h.hitCount("/a") != 1 || len(h.sleeps) != 0 {
		t.Errorf("hits=%d sleeps=%v", h.hitCount("/a"), h.sleeps)
	}
}

func TestSlowTokenFetchHonoursCallerContext(t *testing.T) {
	h := newHarness(t)
	h.handle("/a", jsonOK(`{}`))
	h.tokenGate = make(chan struct{})
	c := h.client(50, 1000)
	first := make(chan error, 1)
	go func() {
		_, err := c.GetJSON(context.Background(), Request{Namespace: "n", Path: "/a"})
		first <- err
	}()
	time.Sleep(50 * time.Millisecond) // the first fetch is now waiting at the token endpoint
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.GetJSON(ctx, Request{Namespace: "n", Path: "/b"})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Errorf("second caller: err=%v after %v; must not wait for the first caller's token fetch", err, time.Since(start))
	}
	close(h.tokenGate)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if n := h.tokens.Load(); n != 1 {
		t.Errorf("token requests = %d, want 1", n)
	}
}

func TestNotFoundCached(t *testing.T) {
	h := newHarness(t)
	c := h.client(50, 1000)
	ctx := context.Background()
	for range 3 {
		if _, err := c.GetJSON(ctx, Request{Namespace: "n", Path: "/gone", TTL: time.Hour, NotFoundTTL: time.Hour}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
	}
	if n := h.hitCount("/gone"); n != 1 {
		t.Errorf("404 fetched %d times, want 1 (negative cache)", n)
	}
	for range 2 {
		_, _ = c.GetJSON(ctx, Request{Namespace: "n", Path: "/gone2", TTL: time.Hour})
	}
	if n := h.hitCount("/gone2"); n != 2 {
		t.Errorf("without NotFoundTTL a 404 is not cached: %d", n)
	}
}
