package wow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/orderbook"
)

// snapshot is one parsed auction listing (commodities or regular auctions)
// reduced to an order book per item. It is read-only once built.
type snapshot struct {
	lastModified string    // raw header, sent back as If-Modified-Since
	modified     time.Time // parsed Last-Modified; zero if absent
	checked      time.Time // when Blizzard last confirmed it
	books        map[int64]orderbook.Book
	tiers        int
	listings     int64
}

// size estimates memory: tiers, regular-auction lots and map entries.
func (sn *snapshot) size() int64 {
	return int64(sn.tiers)*48 + sn.listings*16 + int64(len(sn.books))*64 + 256
}

// rawAuction holds the fields we use from either listing kind.
type rawAuction struct {
	Item struct {
		ID int64 `json:"id"`
	} `json:"item"`
	Quantity  int64 `json:"quantity"`
	UnitPrice int64 `json:"unit_price"` // commodities
	Buyout    int64 `json:"buyout"`     // regular auctions: for the whole stack
}

// decodeAuctions streams {"auctions":[...]} into per-item order books
// without holding the whole body in memory.
func decodeAuctions(r io.Reader, limit int) (*snapshot, error) {
	builders := map[int64]*orderbook.Builder{}
	dec := json.NewDecoder(r)
	if err := expectDelim(dec, '{'); err != nil {
		return nil, err
	}
	count := 0
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if key, _ := tok.(string); key != "auctions" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, err
			}
			continue
		}
		if err := expectDelim(dec, '['); err != nil {
			return nil, err
		}
		for dec.More() {
			if count++; count > limit {
				return nil, fmt.Errorf("auction snapshot has too many listings (over %d)", limit)
			}
			var a rawAuction
			if err := dec.Decode(&a); err != nil {
				return nil, err
			}
			if a.Item.ID <= 0 {
				continue
			}
			b := builders[a.Item.ID]
			if b == nil {
				b = &orderbook.Builder{}
				builders[a.Item.ID] = b
			}
			if a.UnitPrice > 0 {
				b.Add(a.UnitPrice, a.Quantity) // commodity: divisible
			} else {
				b.AddLot(a.Buyout, a.Quantity) // regular auction: bought whole; bid-only stays unknown
			}
		}
		if err := expectDelim(dec, ']'); err != nil {
			return nil, err
		}
	}
	if err := expectDelim(dec, '}'); err != nil {
		return nil, err
	}
	sn := &snapshot{books: make(map[int64]orderbook.Book, len(builders))}
	for id, b := range builders {
		if book := b.Book(); len(book) > 0 {
			sn.books[id] = book
			sn.tiers += len(book)
			sn.listings += book.Auctions()
		}
	}
	return sn, nil
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return fmt.Errorf("unexpected JSON: want %q", want)
	}
	return nil
}

// snapshotFor returns the cached snapshot when recently confirmed, else asks
// Blizzard with If-Modified-Since. If a refresh fails and an older snapshot
// exists, that one is returned with a note.
func (s *Service) snapshotFor(ctx context.Context, rulesetID, houseID int64, commodities bool) (*snapshot, string, error) {
	path := idPath("/data/wow/ruleset/", rulesetID) + idPath("/auctions/", houseID)
	if commodities {
		path += "/commodities"
	}
	key := s.dynamicNS() + " " + path
	cached, _ := s.snapshots.Get(key)
	old, _ := cached.(*snapshot)
	if old != nil && s.now().Sub(old.checked) < recheck {
		return old, "", nil
	}
	var note string
	sn, err := s.snapFlight.Do(ctx, key, func(ctx context.Context) (*snapshot, error) {
		var fresh *snapshot
		ims := ""
		if old != nil {
			ims = old.lastModified
		}
		lm, notModified, err := s.c.GetStream(ctx, blizzard.Request{Namespace: s.dynamicNS(), Path: path}, ims, func(r io.Reader) error {
			var err error
			fresh, err = decodeAuctions(r, s.maxAuctions)
			return err
		})
		switch {
		case err != nil:
			return nil, err
		case notModified && old != nil:
			again := *old
			again.checked = s.now()
			fresh = &again
		case notModified || fresh == nil:
			return nil, errors.New("the Blizzard API sent no auction data")
		default:
			fresh.lastModified = lm
			fresh.modified, _ = http.ParseTime(lm)
			fresh.checked = s.now()
		}
		s.snapshots.Set(key, fresh, fresh.size(), snapshotTTL)
		return fresh, nil
	})
	if err != nil && old != nil && !errors.Is(err, blizzard.ErrNotFound) && ctx.Err() == nil {
		s.log.Warn("auction refresh failed; using the cached snapshot", "path", path, "error", err)
		note = "Using an older cached snapshot because the refresh failed: " + err.Error()
		return old, note, nil
	}
	return sn, note, err
}

// market is one house's two snapshots.
type market struct {
	rulesetID, houseID int64
	commodities        *snapshot
	auctions           *snapshot
	notes              []string
}

// market fetches both snapshots of a house concurrently.
func (s *Service) market(ctx context.Context, rulesetID, houseID int64) (*market, error) {
	if err := ValidateID("ruleset_id", rulesetID); err != nil {
		return nil, err
	}
	if err := ValidateID("house_id", houseID); err != nil {
		return nil, err
	}
	m := &market{rulesetID: rulesetID, houseID: houseID}
	var wg sync.WaitGroup
	var errC, errA error
	var noteC, noteA string
	wg.Go(func() { m.commodities, noteC, errC = s.snapshotFor(ctx, rulesetID, houseID, true) })
	wg.Go(func() { m.auctions, noteA, errA = s.snapshotFor(ctx, rulesetID, houseID, false) })
	wg.Wait()
	if err := errors.Join(errC, errA); err != nil {
		if errors.Is(err, blizzard.ErrNotFound) {
			return nil, notFoundf("no auction house %d in ruleset %d; call wow_list_auction_houses for valid ids", houseID, rulesetID)
		}
		return nil, err
	}
	for _, n := range []string{noteC, noteA} {
		if n != "" {
			m.notes = append(m.notes, n)
		}
	}
	return m, nil
}

// book is an item's merged order book across both snapshots.
func (m *market) book(itemID int64) orderbook.Book {
	return orderbook.Merge(m.commodities.books[itemID], m.auctions.books[itemID])
}

// source says which snapshot lists the item.
func (m *market) source(itemID int64) string {
	_, c := m.commodities.books[itemID]
	_, a := m.auctions.books[itemID]
	switch {
	case c && a:
		return "both"
	case c:
		return "commodities"
	case a:
		return "auctions"
	}
	return "none"
}

// itemIDs lists every item with listings in either snapshot.
func (m *market) itemIDs() []int64 {
	ids := make([]int64, 0, len(m.commodities.books)+len(m.auctions.books))
	for id := range m.commodities.books {
		ids = append(ids, id)
	}
	for id := range m.auctions.books {
		if _, dup := m.commodities.books[id]; !dup {
			ids = append(ids, id)
		}
	}
	return ids
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
