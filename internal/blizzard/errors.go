package blizzard

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound means Blizzard answered 404: the thing does not exist (or is
// not visible). It is an answer, not a failure, and is never retried.
var ErrNotFound = errors.New("not found")

// ErrTooLarge means a response body exceeded its size cap.
var ErrTooLarge = errors.New("the Blizzard API response exceeded the size limit")

// StatusError is an unexpected HTTP status from the API.
type StatusError struct {
	Status     int
	Path       string
	RetryAfter time.Duration // set for a 429 whose Retry-After was too long to wait
}

func (e *StatusError) Error() string {
	switch {
	case e.Status == 429:
		msg := fmt.Sprintf("the Blizzard API is rate limiting requests (HTTP 429) for %s", e.Path)
		if e.RetryAfter > 0 {
			return fmt.Sprintf("%s; try again in %d seconds", msg, int(e.RetryAfter.Seconds()))
		}
		return msg + "; try again shortly"
	case e.Status >= 500:
		return fmt.Sprintf("the Blizzard API is unavailable (HTTP %d) for %s; try again later", e.Status, e.Path)
	case e.Status == 401 || e.Status == 403:
		return fmt.Sprintf("the Blizzard API refused access (HTTP %d) for %s; check the API client at develop.battle.net", e.Status, e.Path)
	}
	return fmt.Sprintf("the Blizzard API returned HTTP %d for %s", e.Status, e.Path)
}

// limitReader reads at most n bytes and fails with ErrTooLarge beyond that,
// instead of silently truncating like io.LimitReader.
func limitReader(r io.Reader, n int64) io.Reader { return &limited{r: r, left: n} }

type limited struct {
	r    io.Reader
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left < 0 {
		return 0, ErrTooLarge
	}
	// Read one byte past the limit to tell "exactly n" from "more than n".
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	if l.left < 0 {
		return n - int(-l.left), ErrTooLarge
	}
	return n, err
}

// maxParsedRetryAfter bounds a parsed Retry-After so the arithmetic cannot
// overflow; anything this long fails the request anyway.
const maxParsedRetryAfter = time.Hour

// parseRetryAfter reads a Retry-After header in seconds or any HTTP-date
// form, clamped to [0, maxParsedRetryAfter].
func parseRetryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if s, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.Duration(min(max(s, 0), int64(maxParsedRetryAfter/time.Second))) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return min(max(t.Sub(now), 0), maxParsedRetryAfter)
	}
	return 0
}
