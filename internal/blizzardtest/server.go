// Package blizzardtest is a fake of the Blizzard token and API hosts, served
// over TLS with synthetic data, for tests only. It never touches the network.
package blizzardtest

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/secret"
)

// Credentials the fake accepts.
const (
	ClientID     = "fake-client-id"
	ClientSecret = "fake-client-secret-0123456789"
	Token        = "fake-access-token-abcdef"
)

// Server is a running fake.
type Server struct {
	srv       *httptest.Server
	mu        sync.Mutex
	hits      map[string]int
	overrides map[string]http.HandlerFunc
}

// New starts a fake that stops when the test ends.
func New(t testing.TB) *Server {
	s := &Server{hits: map[string]int{}, overrides: map[string]http.HandlerFunc{}}
	s.srv = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	s.srv.Config.ErrorLog = log.New(io.Discard, "", 0) // TLS noise at shutdown
	s.srv.StartTLS()
	t.Cleanup(s.srv.Close)
	return s
}

// Client returns a blizzard.Client wired to the fake.
func (s *Server) Client(t testing.TB, perSecond, perHour int) *blizzard.Client {
	t.Helper()
	c, err := blizzard.New(blizzard.Options{
		ClientID:     ClientID,
		ClientSecret: secret.New(ClientSecret),
		Endpoints:    blizzard.Endpoints{TokenURL: s.srv.URL + "/token", APIBase: s.srv.URL},
		PerSecond:    perSecond,
		PerHour:      perHour,
		HTTPClient:   s.srv.Client(),
	})
	if err != nil {
		t.Fatalf("blizzard.New: %v", err)
	}
	return c
}

// Handle overrides the answer for a path in every namespace.
func (s *Server) Handle(path string, h http.HandlerFunc) {
	s.mu.Lock()
	s.overrides[path] = h
	s.mu.Unlock()
}

// Total counts every API request (token requests excluded).
func (s *Server) Total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, v := range s.hits {
		n += v
	}
	return n
}

// Hits counts requests for a namespace and path.
func (s *Server) Hits(namespace, path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits[namespace+" "+path]
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/token" {
		id, sec, ok := r.BasicAuth()
		if r.Method != http.MethodPost || !ok || id != ClientID || sec != ClientSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"` + Token + `","token_type":"bearer","expires_in":86399}`))
		return
	}
	ns := r.Header.Get("Battlenet-Namespace")
	s.mu.Lock()
	s.hits[ns+" "+r.URL.Path]++
	override := s.overrides[r.URL.Path]
	s.mu.Unlock()

	if r.Header.Get("Authorization") != "Bearer "+Token || r.URL.Query().Has("access_token") {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.URL.Query().Get("locale") != "en_US" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if override != nil {
		override(w, r)
		return
	}
	body, ok := s.lookup(ns, r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if ns == "dynamic-forever-us" && strings.Contains(r.URL.Path, "/auctions/") && !strings.HasSuffix(r.URL.Path, "/index") {
		if r.Header.Get("If-Modified-Since") == LastModified {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", LastModified)
	}
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	_, _ = w.Write([]byte(body))
}

func (s *Server) lookup(ns string, r *http.Request) (string, bool) {
	var m map[string]string
	switch ns {
	case "static-forever-us":
		if r.URL.Path == "/data/wow/search/item" {
			q := strings.ToLower(r.URL.Query().Get("name.en_US"))
			if q == "test dye" {
				return DyeSearch, true
			}
			if strings.Contains("testcloth bolt sample sword of testing", q) {
				return searchResult, true
			}
			return `{"page":1,"pageSize":0,"pageCount":0,"results":[]}`, true
		}
		m = static
	case "static-classic1x-us":
		m = classic
	case "static-us":
		m = retail
	case "dynamic-forever-us":
		m = dynamic
	case "profile-forever-us":
		m = profile
	}
	body, ok := m[r.URL.Path]
	return body, ok
}
