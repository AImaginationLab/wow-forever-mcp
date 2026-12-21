package wow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
)

// DealWarning is shown with every deal list.
const DealWarning = "Listings can be wrong or bait; check in game before buying."

// Deal is an item listed well under its market price.
type Deal struct {
	ItemID          int64   `json:"item_id"`
	Name            string  `json:"name,omitempty"`
	Cheapest        Money   `json:"cheapest_unit_price"`
	Market          Money   `json:"market_unit_price"`
	Ratio           float64 `json:"ratio" jsonschema:"cheapest / market"`
	Units           int64   `json:"units" jsonschema:"units buyable at or below max_ratio x market"`
	Auctions        int64   `json:"auctions"`
	Cost            Money   `json:"cost" jsonschema:"to buy those units"`
	RevenueAfterCut Money   `json:"revenue_after_cut" jsonschema:"relisting them at the market price, minus the 5% cut"`
	Profit          Money   `json:"profit"`
}

// Deals is the answer of wow_find_deals.
type Deals struct {
	HouseID      int64    `json:"house_id"`
	Deals        []Deal   `json:"deals" jsonschema:"largest profit first"`
	ItemsScanned int      `json:"items_scanned"`
	Warning      string   `json:"warning"`
	Notes        []string `json:"notes,omitempty"`
}

// FindDeals scans every item in the house snapshot (no per-item API calls)
// for listings at or below maxRatio x market price, then looks up names for
// the returned items only.
func (s *Service) FindDeals(ctx context.Context, rulesetID, houseID int64, maxRatio float64, minProfit int64, limit int) (*Deals, error) {
	if maxRatio < 0.1 || maxRatio > 0.95 || math.IsNaN(maxRatio) {
		return nil, fmt.Errorf("max_ratio must be between 0.1 and 0.95 (got %g)", maxRatio)
	}
	if err := validateRange("min_profit_copper", minProfit, 0, math.MaxInt32*int64(10000)); err != nil {
		return nil, err
	}
	if err := validateRange("limit", int64(limit), 1, 25); err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	ids := m.itemIDs()
	out := &Deals{HouseID: houseID, Deals: []Deal{}, ItemsScanned: len(ids), Warning: DealWarning, Notes: m.notes}
	for _, id := range ids {
		book := m.book(id)
		market, ok := book.Market()
		cheapest, _ := book.Cheapest()
		threshold := dealThreshold(market, maxRatio)
		if !ok || cheapest > threshold {
			continue
		}
		units, auctions := book.AtOrBelow(threshold)
		cost := book.CostToBuy(units).Total
		revenue := afterCut(market * units)
		if profit := revenue - cost; profit >= minProfit && profit > 0 {
			out.Deals = append(out.Deals, Deal{
				ItemID: id, Cheapest: NewMoney(cheapest), Market: NewMoney(market),
				Ratio: math.Round(float64(cheapest)/float64(market)*1000) / 1000, Units: units, Auctions: auctions,
				Cost: NewMoney(cost), RevenueAfterCut: NewMoney(revenue), Profit: NewMoney(profit),
			})
		}
	}
	slices.SortFunc(out.Deals, func(a, b Deal) int {
		return cmp.Or(cmp.Compare(b.Profit.Copper, a.Profit.Copper), cmp.Compare(a.ItemID, b.ItemID))
	})
	out.Deals = out.Deals[:min(limit, len(out.Deals))]
	names := s.itemNames(ctx, func(yield func(int64) bool) {
		for _, d := range out.Deals {
			if !yield(d.ItemID) {
				return
			}
		}
	})
	for i := range out.Deals {
		out.Deals[i].Name = names[out.Deals[i].ItemID]
	}
	return out, nil
}

// itemNames looks up names (static, cached) with a few workers; failures
// leave the name empty.
func (s *Service) itemNames(ctx context.Context, ids func(func(int64) bool)) map[int64]string {
	items := s.items(ctx, ids)
	names := make(map[int64]string, len(items))
	for id, it := range items {
		if it.err == nil {
			names[id] = it.item.Name
		}
	}
	return names
}

type itemResult struct {
	item *Item
	err  error
}

// items looks up items with lookupWorkers workers.
func (s *Service) items(ctx context.Context, ids func(func(int64) bool)) map[int64]itemResult {
	out := map[int64]itemResult{}
	var mu sync.Mutex
	jobs := make(chan int64)
	var wg sync.WaitGroup
	for range lookupWorkers {
		wg.Go(func() {
			for id := range jobs {
				it, err := s.Item(ctx, id)
				mu.Lock()
				out[id] = itemResult{it, err}
				mu.Unlock()
			}
		})
	}
	seen := map[int64]bool{}
	for id := range ids {
		if !seen[id] {
			seen[id] = true
			jobs <- id
		}
	}
	close(jobs)
	wg.Wait()
	return out
}

// VendorFlip is a vendor good that sells on the auction house for more than
// a vendor charges.
type VendorFlip struct {
	ItemID               int64  `json:"item_id"`
	Name                 string `json:"name"`
	VendorType           string `json:"vendor_type"`
	VendorPricePerUnit   Money  `json:"vendor_price_per_unit" jsonschema:"rounded; under 1c shows as 0c for goods sold in large stacks"`
	VendorStackSize      int64  `json:"vendor_stack_size" jsonschema:"items per vendor purchase"`
	MarketUnit           Money  `json:"market_unit_price"`
	ProfitPerUnit        Money  `json:"profit_per_unit" jsonschema:"market price after the 5% cut minus the vendor price, rounded"`
	ProfitPerVendorStack Money  `json:"profit_per_vendor_stack"`
	Listed               int64  `json:"listed_quantity" jsonschema:"competition: units already listed"`
}

// Skipped is a vendor good left out, with the reason.
type Skipped struct {
	ItemID int64  `json:"item_id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// VendorFlips is the answer of wow_vendor_flips.
type VendorFlips struct {
	HouseID int64        `json:"house_id"`
	Flips   []VendorFlip `json:"flips" jsonschema:"largest profit per unit first"`
	Skipped []Skipped    `json:"skipped" jsonschema:"goods with an unknown vendor or market price"`
	Notes   []string     `json:"notes,omitempty"`
}

// VendorFlips compares the curated vendor goods' vendor prices (item API,
// cached 24 h) with their market price after the cut.
func (s *Service) VendorFlips(ctx context.Context, rulesetID, houseID, minProfit int64, limit int) (*VendorFlips, error) {
	if err := validateRange("min_profit_copper", minProfit, 0, math.MaxInt32*int64(10000)); err != nil {
		return nil, err
	}
	if err := validateRange("limit", int64(limit), 1, 60); err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	items := s.items(ctx, func(yield func(int64) bool) {
		for _, g := range s.vendorGoods {
			if !yield(g.ID) {
				return
			}
		}
	})
	out := &VendorFlips{HouseID: houseID, Flips: []VendorFlip{}, Skipped: []Skipped{}, Notes: m.notes}
	type ranked struct {
		f     VendorFlip
		exact float64
	}
	var flips []ranked
	for _, g := range s.vendorGoods {
		res := items[g.ID]
		skip := func(reason string) {
			out.Skipped = append(out.Skipped, Skipped{ItemID: g.ID, Name: g.Name, Reason: reason})
		}
		switch {
		case errors.Is(res.err, blizzard.ErrNotFound):
			skip("item not found in the API")
			continue
		case res.err != nil:
			skip("item lookup failed: " + res.err.Error())
			continue
		case res.item.vendorStackPrice <= 0:
			skip("vendor price unknown (the API lists no purchase price)")
			continue
		}
		book := m.book(g.ID)
		market, ok := book.Market()
		if !ok {
			skip("not on the auction house")
			continue
		}
		stack := int64(res.item.VendorStackSize)
		stackPrice := res.item.vendorStackPrice
		perStack := afterCut(market*stack) - stackPrice
		exact := float64(perStack) / float64(stack)
		if exact < float64(minProfit) || perStack <= 0 {
			continue
		}
		flips = append(flips, ranked{exact: exact, f: VendorFlip{
			ItemID: g.ID, Name: g.Name, VendorType: g.VendorType,
			VendorPricePerUnit: NewMoney(int64(math.Round(float64(stackPrice) / float64(stack)))), VendorStackSize: stack,
			MarketUnit: NewMoney(market), ProfitPerUnit: NewMoney(int64(math.Round(exact))),
			ProfitPerVendorStack: NewMoney(perStack), Listed: book.Quantity(),
		}})
	}
	slices.SortFunc(flips, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.exact, a.exact), cmp.Compare(a.f.ItemID, b.f.ItemID))
	})
	for _, r := range flips[:min(limit, len(flips))] {
		out.Flips = append(out.Flips, r.f)
	}
	return out, nil
}
