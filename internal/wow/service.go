// Package wow turns WoW Forever API responses into small, typed, sanitised
// results. It builds every path from validated values with url.PathEscape.
package wow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/flight"
)

// Cache lifetimes.
const (
	staticTTL  = 24 * time.Hour
	profileTTL = 5 * time.Minute
	indexTTL   = time.Hour
	// A 404 is cached too, so unknown ids and the static namespace fallback
	// are not requested again: 1 h for static data, 1 min for profiles.
	staticNotFoundTTL  = time.Hour
	profileNotFoundTTL = time.Minute
	otherNotFoundTTL   = 5 * time.Minute
	// recheck is how long an auction snapshot is reused before a conditional
	// GET asks whether Blizzard has a newer one.
	recheck = 5 * time.Minute
	// snapshotTTL bounds how long an unused snapshot stays in memory.
	snapshotTTL = 3 * time.Hour
	// snapshotBytes is the memory budget for parsed auction snapshots.
	snapshotBytes = 64 << 20
	// maxAuctions caps the listings read from one snapshot.
	maxAuctions = 1_000_000
)

// Service answers WoW Forever questions through a blizzard.Client.
type Service struct {
	c           *blizzard.Client
	region      string
	log         *slog.Logger
	snapshots   *blizzard.Cache
	snapFlight  flight.Group[*snapshot]
	now         func() time.Time
	maxAuctions int
	vendorGoods []VendorGood
	faire       FaireData
}

// New returns a service for region "us" or "eu".
func New(c *blizzard.Client, region string, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		c: c, region: region, log: logger,
		snapshots:   blizzard.NewCache(snapshotBytes),
		now:         time.Now,
		maxAuctions: maxAuctions,
		vendorGoods: mustLoad(loadVendorGoods()),
		faire:       mustLoad(loadFaire()),
	}
}

func (s *Service) dynamicNS() string { return "dynamic-forever-" + s.region }
func (s *Service) profileNS() string { return "profile-forever-" + s.region }

// staticNS lists the static namespaces in fallback order.
func (s *Service) staticNS() []string {
	return []string{"static-forever-" + s.region, "static-classic1x-" + s.region, "static-" + s.region}
}

// notFound is a 404 with an actionable message; errors.Is(err, blizzard.ErrNotFound) holds.
type notFound struct{ msg string }

func (e *notFound) Error() string        { return e.msg }
func (e *notFound) Is(target error) bool { return target == blizzard.ErrNotFound }

func notFoundf(format string, args ...any) error { return &notFound{msg: fmt.Sprintf(format, args...)} }

// getJSON fetches and decodes one resource.
func (s *Service) getJSON(ctx context.Context, ns, path string, q url.Values, ttl time.Duration, out any) error {
	body, err := s.c.GetJSON(ctx, blizzard.Request{Namespace: ns, Path: path, Query: q, TTL: ttl, NotFoundTTL: notFoundTTL(ttl)})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("unexpected response from the Blizzard API for %s", path)
	}
	return nil
}

func notFoundTTL(ttl time.Duration) time.Duration {
	switch ttl {
	case staticTTL:
		return staticNotFoundTTL
	case profileTTL:
		return profileNotFoundTTL
	}
	return otherNotFoundTTL
}

// getStatic tries each static namespace in turn while the answer is 404.
// It returns the namespace that answered.
func (s *Service) getStatic(ctx context.Context, path string, out any) (string, error) {
	for _, ns := range s.staticNS() {
		err := s.getJSON(ctx, ns, path, nil, staticTTL, out)
		if err == nil {
			return ns, nil
		}
		if !errors.Is(err, blizzard.ErrNotFound) {
			return "", err
		}
	}
	return "", blizzard.ErrNotFound
}

// idPath builds "/prefix/{id}" from a validated id.
func idPath(prefix string, id int64) string {
	return prefix + url.PathEscape(strconv.FormatInt(id, 10))
}

// ref is a {id, name} link inside a Blizzard response.
type ref struct {
	ID   int64     `json:"id"`
	Name Localized `json:"name"`
}

// typed is a {type, name} enum inside a Blizzard response.
type typed struct {
	Type string    `json:"type"`
	Name Localized `json:"name"`
}

// Ref is an id and name in our output.
type Ref struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Stat is one item stat.
type Stat struct {
	Type  string `json:"type" jsonschema:"stat id, e.g. STAMINA or INTELLECT"`
	Value int64  `json:"value"`
}

type rawStat struct {
	Type  typed `json:"type"`
	Value int64 `json:"value"`
}

type rawSpell struct {
	Description Localized `json:"description"`
}

const maxListLen = 50

func stats(raw []rawStat) []Stat {
	out := []Stat{}
	for _, st := range raw {
		if len(out) == maxListLen {
			break
		}
		if t := Clean(st.Type.Type, 40); t != "" {
			out = append(out, Stat{Type: t, Value: st.Value})
		}
	}
	return out
}

func effects(raw []rawSpell) []string {
	out := []string{}
	for _, sp := range raw {
		if len(out) == maxListLen {
			break
		}
		if d := sp.Description.Text(); d != "" {
			out = append(out, d)
		}
	}
	return out
}
