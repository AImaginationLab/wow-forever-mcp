package wow

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

const (
	commodities = "/data/wow/ruleset/1/auctions/116/commodities"
	regular     = "/data/wow/ruleset/1/auctions/116"
)

func TestAuctionPrices(t *testing.T) {
	s, _ := newService(t)
	p, err := s.AuctionPrices(context.Background(), 1, blizzardtest.House, []int64{1001, 1002, 1003, 4242})
	if err != nil {
		t.Fatal(err)
	}
	if p.HouseID != 116 || p.RulesetID != 1 || len(p.Items) != 4 {
		t.Fatalf("prices: %+v", p)
	}
	byID := map[int64]ItemPrice{}
	for _, it := range p.Items {
		byID[it.ItemID] = it
	}
	// Cloth: 100 x12, 120 x5, 500 x1 => 18 units, weighted median 100.
	cloth := byID[1001]
	if !cloth.Listed || cloth.Cheapest.Copper != 100 || cloth.Median.Copper != 100 || cloth.Market.Copper != 100 || cloth.Quantity != 18 ||
		cloth.Auctions != 4 || cloth.Source != "commodities" {
		t.Errorf("cloth: %+v", cloth)
	}
	// Sword: buyouts 1,500,000 and 1,234,567; the bid-only auction is ignored.
	sword := byID[1002]
	if sword.Cheapest.Copper != 1234567 || sword.Cheapest.Text != "123g 45s 67c" || sword.Quantity != 2 ||
		sword.Auctions != 2 || sword.Median.Copper != 1234567 || sword.Source != "auctions" {
		t.Errorf("sword: %+v", sword)
	}
	// Helm: one stack of 2 for 20,001 => 10,000 each (rounded down).
	if helm := byID[1003]; helm.Cheapest.Copper != 10000 || helm.Quantity != 2 || helm.Auctions != 1 {
		t.Errorf("helm: %+v", helm)
	}
	none := byID[4242]
	if none.Listed || none.Cheapest != nil || none.Median != nil || none.Quantity != 0 || none.Source != "none" {
		t.Errorf("unlisted: %+v", none)
	}
	want := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC).Format(time.RFC3339)
	if cloth.SnapshotTime != want || p.CommoditiesSnapshot != want || p.AuctionsSnapshot != want {
		t.Errorf("snapshot times: %q %q %q, want %q", cloth.SnapshotTime, p.CommoditiesSnapshot, p.AuctionsSnapshot, want)
	}
}

func TestSnapshotCachedAndRevalidated(t *testing.T) {
	s, fake := newService(t)
	ctx := context.Background()
	clock := time.Now()
	var mu sync.Mutex
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	for range 3 {
		if _, err := s.AuctionPrices(ctx, 1, 116, []int64{1001}); err != nil {
			t.Fatal(err)
		}
	}
	if n := fake.Hits("dynamic-forever-us", commodities); n != 1 {
		t.Errorf("commodities fetched %d times, want 1", n)
	}
	mu.Lock()
	clock = clock.Add(6 * time.Minute) // past the recheck interval
	mu.Unlock()
	p, err := s.AuctionPrices(ctx, 1, 116, []int64{1001})
	if err != nil {
		t.Fatal(err)
	}
	if n := fake.Hits("dynamic-forever-us", commodities); n != 2 {
		t.Errorf("want a conditional re-check, got %d fetches", n)
	}
	if p.Items[0].Cheapest.Copper != 100 {
		t.Errorf("304 must keep the cached snapshot: %+v", p.Items[0])
	}
}

func TestSnapshotSingleflight(t *testing.T) {
	s, fake := newService(t)
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.AuctionPrices(context.Background(), 1, 116, []int64{1001}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := fake.Hits("dynamic-forever-us", commodities); n != 1 {
		t.Errorf("commodities fetched %d times, want 1", n)
	}
}

func TestAuctionPricesUnknownHouse(t *testing.T) {
	s, _ := newService(t)
	_, err := s.AuctionPrices(context.Background(), 1, 999, []int64{1001})
	if !errors.Is(err, blizzard.ErrNotFound) || !strings.Contains(err.Error(), "wow_list_auction_houses") {
		t.Errorf("err = %v", err)
	}
}

func TestAuctionSnapshotTooLarge(t *testing.T) {
	s, fake := newService(t)
	s.maxAuctions = 3
	_, err := s.AuctionPrices(context.Background(), 1, 116, []int64{1001})
	if err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("err = %v", err)
	}
	_ = fake
}

func TestAuctionSnapshotMalformed(t *testing.T) {
	s, fake := newService(t)
	fake.Handle(commodities, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Last-Modified", blizzardtest.LastModified)
		_, _ = w.Write([]byte(`{"auctions":[{"id":1,"item":{"id":1001},"quantity":1,"unit_price":5},`))
	})
	if _, err := s.AuctionPrices(context.Background(), 1, 116, []int64{1001}); err == nil {
		t.Error("truncated snapshot accepted")
	}
}

func TestStaleSnapshotOnRefreshFailure(t *testing.T) {
	s, fake := newService(t)
	ctx := context.Background()
	clock := time.Now()
	var mu sync.Mutex
	s.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	if _, err := s.AuctionPrices(ctx, 1, 116, []int64{1001}); err != nil {
		t.Fatal(err)
	}
	fake.Handle(commodities, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) })
	mu.Lock()
	clock = clock.Add(10 * time.Minute)
	mu.Unlock()
	p, err := s.AuctionPrices(ctx, 1, 116, []int64{1001})
	if err != nil {
		t.Fatalf("a failed refresh with a cached snapshot must not fail: %v", err)
	}
	if p.Items[0].Cheapest.Copper != 100 || len(p.Notes) != 1 || !strings.Contains(p.Notes[0], "older cached snapshot") {
		t.Errorf("stale result: %+v notes %v", p.Items[0], p.Notes)
	}
}
