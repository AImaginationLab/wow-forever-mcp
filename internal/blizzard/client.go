// Package blizzard is a hardened, read-only client for the Battle.net API:
// fixed hosts, OAuth client credentials, rate limits, retries, size caps,
// an in-memory cache and secret scrubbing.
package blizzard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/flight"
	"github.com/AImaginationLab/wow-forever-mcp/internal/secret"
)

const (
	// Locale is sent with every API request.
	Locale = "en_US"

	userAgent      = "wow-forever-mcp (+https://github.com/AImaginationLab/wow-forever-mcp)"
	requestTimeout = 30 * time.Second
	streamTimeout  = 120 * time.Second
	maxRetries     = 2
	maxRetryAfter  = 30 * time.Second
	retryBase      = 500 * time.Millisecond

	// DefaultJSONLimit caps ordinary JSON bodies.
	DefaultJSONLimit = 2 << 20
	// DefaultStreamLimit caps auction snapshots (decompressed).
	DefaultStreamLimit = 64 << 20
	// DefaultCacheBytes is the budget of the JSON response cache.
	DefaultCacheBytes = 32 << 20
)

// Options configure a Client.
type Options struct {
	ClientID     string
	ClientSecret secret.Secret
	Endpoints    Endpoints
	PerSecond    int
	PerHour      int
	Logger       *slog.Logger
	// HTTPClient is for tests (e.g. an httptest TLS client). Its transport is
	// wrapped by the host guard and redirects are always refused.
	HTTPClient *http.Client
}

// Client talks to the Blizzard API. It is safe for concurrent use.
type Client struct {
	api         *url.URL
	http        *http.Client
	tokens      *tokenSource
	limiter     *limiter
	cache       *Cache
	flight      flight.Group[[]byte]
	log         *slog.Logger
	scrub       *secret.Scrubber
	sleep       func(context.Context, time.Duration) error
	jitter      func(time.Duration) time.Duration
	jsonLimit   int64
	streamLimit int64
}

// Request names one API resource.
type Request struct {
	Namespace string        // Battlenet-Namespace header
	Path      string        // escaped path, built from validated values
	Query     url.Values    // optional; locale is added
	TTL       time.Duration // cache lifetime for GetJSON; 0 = no caching
	// NotFoundTTL caches a 404 for GetJSON, so unknown ids and namespace
	// fallbacks are not requested again; 0 = do not cache 404s.
	NotFoundTTL time.Duration
}

// New builds a client. It makes no network calls.
func New(opts Options) (*Client, error) {
	tokenURL, api, err := opts.Endpoints.parse()
	if err != nil {
		return nil, err
	}
	if opts.PerSecond < 1 || opts.PerHour < 1 {
		return nil, errors.New("rate limits must be at least 1")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.TLSHandshakeTimeout = 10 * time.Second
	base.ResponseHeaderTimeout = requestTimeout
	base.MaxIdleConnsPerHost = 8
	var hc http.Client
	if opts.HTTPClient != nil {
		hc = *opts.HTTPClient
	}
	if hc.Transport == nil {
		hc.Transport = base
	}
	hc.Transport = &guardTransport{base: hc.Transport, hosts: map[string]bool{tokenURL.Host: true, api.Host: true}}
	hc.CheckRedirect = refuseRedirect

	scrub := secret.NewScrubber()
	scrub.Add(opts.ClientSecret.Reveal())
	lim := newLimiter(opts.PerSecond, opts.PerHour, time.Now)
	return &Client{
		api:  api,
		http: &hc,
		tokens: &tokenSource{
			url: tokenURL.String(), id: opts.ClientID, secret: opts.ClientSecret,
			http: &hc, limiter: lim, scrub: scrub, now: time.Now,
		},
		limiter:     lim,
		cache:       NewCache(DefaultCacheBytes),
		log:         logger,
		scrub:       scrub,
		sleep:       sleepCtx,
		jitter:      func(d time.Duration) time.Duration { return rand.N(d) },
		jsonLimit:   DefaultJSONLimit,
		streamLimit: DefaultStreamLimit,
	}, nil
}

// GetJSON returns the body of a 200 response, from the cache when fresh.
// Identical concurrent requests share one HTTP call. A 404 is ErrNotFound.
func (c *Client) GetJSON(ctx context.Context, r Request) ([]byte, error) {
	u, err := c.url(r)
	if err != nil {
		return nil, err
	}
	key := r.Namespace + " " + u
	if v, ok := c.cache.Get(key); ok {
		if _, gone := v.(notFound); gone {
			return nil, ErrNotFound
		}
		return v.([]byte), nil
	}
	return c.flight.Do(ctx, key, func(ctx context.Context) ([]byte, error) {
		var body []byte
		_, err := c.do(ctx, u, r, "", requestTimeout, func(resp *http.Response) error {
			var err error
			body, err = io.ReadAll(limitReader(resp.Body, c.jsonLimit))
			return err
		})
		if errors.Is(err, ErrNotFound) {
			c.cache.Set(key, notFound{}, int64(len(key)+64), r.NotFoundTTL)
		}
		if err != nil {
			return nil, err
		}
		c.cache.Set(key, body, int64(len(body)+len(key)+64), r.TTL)
		return body, nil
	})
}

// notFound is the cached marker of a 404.
type notFound struct{}

// GetStream makes a conditional GET and hands a 200 body (size-capped) to fn
// as a stream. It reports the Last-Modified header, or notModified on a 304.
// It does not deduplicate or cache; callers do that with their parsed result.
func (c *Client) GetStream(ctx context.Context, r Request, ifModifiedSince string, fn func(io.Reader) error) (lastModified string, notModified bool, err error) {
	u, err := c.url(r)
	if err != nil {
		return "", false, err
	}
	status, err := c.do(ctx, u, r, ifModifiedSince, streamTimeout, func(resp *http.Response) error {
		if resp.StatusCode == http.StatusNotModified {
			return nil
		}
		lastModified = resp.Header.Get("Last-Modified")
		return fn(limitReader(resp.Body, c.streamLimit))
	})
	return lastModified, status == http.StatusNotModified, err
}

// url joins the fixed API base with a checked path and the query.
func (c *Client) url(r Request) (string, error) {
	p := r.Path
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "?#\\") {
		return "", fmt.Errorf("invalid API path")
	}
	for _, seg := range strings.Split(p, "/") {
		if dec, err := url.PathUnescape(seg); err != nil || dec == "." || dec == ".." || strings.Contains(dec, "/") {
			return "", fmt.Errorf("invalid API path")
		}
	}
	q := url.Values{}
	for k, v := range r.Query {
		q[k] = v
	}
	q.Set("locale", Locale)
	u, err := url.Parse(c.api.String() + p + "?" + q.Encode())
	if err != nil || u.Host != c.api.Host || u.Scheme != "https" {
		return "", fmt.Errorf("invalid API path")
	}
	return u.String(), nil
}

// do runs the request with rate limiting, one token refresh on 401, and up
// to maxRetries retries with jitter for 429 and 5xx. read is called for a
// 200 or 304 while the per-attempt deadline still applies.
func (c *Client) do(ctx context.Context, u string, r Request, ims string, timeout time.Duration, read func(*http.Response) error) (int, error) {
	refreshed := false
	for attempt := 0; ; {
		if err := c.limiter.Acquire(ctx); err != nil {
			return 0, err
		}
		tok, err := c.tokens.Token(ctx)
		if err != nil {
			return 0, err
		}
		status, retryAfter, err := c.attempt(ctx, u, r, tok, ims, timeout, read)
		switch {
		case err != nil:
			return status, err
		case status == http.StatusOK || status == http.StatusNotModified:
			return status, nil
		case status == http.StatusNotFound:
			return status, ErrNotFound
		case status == http.StatusUnauthorized && !refreshed:
			c.tokens.Invalidate(tok)
			refreshed = true
			continue
		case (status == http.StatusTooManyRequests || status >= 500) && attempt < maxRetries:
			delay := retryAfter
			if delay == 0 {
				backoff := retryBase << attempt
				delay = backoff + c.jitter(backoff/2)
			}
			if delay > maxRetryAfter {
				return status, &StatusError{Status: status, Path: r.Path, RetryAfter: delay}
			}
			c.log.Warn("blizzard API busy, retrying", "path", r.Path, "status", status, "delay", delay)
			if err := c.sleep(ctx, delay); err != nil {
				return status, err
			}
			attempt++
		default:
			return status, &StatusError{Status: status, Path: r.Path}
		}
	}
}

func (c *Client) attempt(ctx context.Context, u string, r Request, tok, ims string, timeout time.Duration, read func(*http.Response) error) (int, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid API request")
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Battlenet-Namespace", r.Namespace)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if ims != "" {
		req.Header.Set("If-Modified-Since", ims)
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		c.log.Debug("blizzard request failed", "path", r.Path, "namespace", r.Namespace)
		if errors.Is(err, errRedirect) {
			return 0, 0, errRedirect
		}
		return 0, 0, fmt.Errorf("Blizzard API request for %s failed: %w", r.Path, c.scrub.Error(err))
	}
	defer drainClose(resp.Body)
	c.log.Debug("blizzard request", "path", r.Path, "namespace", r.Namespace, "status", resp.StatusCode, "elapsed", time.Since(start).Round(time.Millisecond))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotModified {
		return resp.StatusCode, parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()), nil
	}
	if err := read(resp); err != nil {
		if errors.Is(err, ErrTooLarge) {
			return resp.StatusCode, 0, fmt.Errorf("%w (%s)", ErrTooLarge, r.Path)
		}
		return resp.StatusCode, 0, fmt.Errorf("reading the Blizzard API response for %s: %w", r.Path, c.scrub.Error(err))
	}
	return resp.StatusCode, 0, nil
}

// drainClose reads a little of what is left so the connection can be reused.
func drainClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 4<<10))
	_ = body.Close()
}
