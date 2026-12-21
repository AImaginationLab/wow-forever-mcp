package wow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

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
	Listed          int64   `json:"listed_quantity" jsonschema:"units listed in all"`
	Quality         string  `json:"quality,omitempty"`
}

// Deals is the answer of wow_find_deals.
type Deals struct {
	HouseID      int64    `json:"house_id"`
	HouseLabel   string   `json:"house_label,omitempty" jsonschema:"faction and realm type of the house"`
	SnapshotTime string   `json:"snapshot_time,omitempty" jsonschema:"newest snapshot Last-Modified (RFC 3339)"`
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
	if err := validateRange("min_profit_copper", minProfit, 0, MaxProfitCopper); err != nil {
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
	out := &Deals{HouseID: houseID, HouseLabel: HouseLabel(houseID), SnapshotTime: m.newestSnapshot(), Deals: []Deal{}, ItemsScanned: len(ids), Warning: DealWarning, Notes: m.notes}
	for _, id := range ids {
		book := m.book(id)
		market, ok := book.Market()
		cheapest, _ := book.Cheapest()
		threshold := dealThreshold(market, maxRatio)
		if !ok || cheapest > threshold {
			continue
		}
		units, auctions := book.AtOrBelow(threshold)
		cost := book.CostAtOrBelow(threshold) // every deal listing, whole auctions at their buyout
		revenue := afterCut(market * units)
		if profit := revenue - cost; profit >= minProfit && profit > 0 {
			out.Deals = append(out.Deals, Deal{
				ItemID: id, Cheapest: NewMoney(cheapest), Market: NewMoney(market),
				Ratio: math.Round(float64(cheapest)/float64(market)*1000) / 1000, Units: units, Auctions: auctions,
				Cost: NewMoney(cost), RevenueAfterCut: NewMoney(revenue), Profit: NewMoney(profit), Listed: book.Quantity(),
			})
		}
	}
	slices.SortFunc(out.Deals, func(a, b Deal) int {
		return cmp.Or(cmp.Compare(b.Profit.Copper, a.Profit.Copper), cmp.Compare(a.ItemID, b.ItemID))
	})
	out.Deals = out.Deals[:min(limit, len(out.Deals))]
	ids = make([]int64, 0, len(out.Deals))
	for _, d := range out.Deals {
		ids = append(ids, d.ItemID)
	}
	items, lookups := s.items(ctx, ids) // names are optional
	blank := 0
	for i := range out.Deals {
		if it := items[out.Deals[i].ItemID]; it.item != nil {
			out.Deals[i].Name, out.Deals[i].Quality = it.item.Name, it.item.Quality
		} else {
			blank++
		}
	}
	if blank > 0 {
		why := lookups.stopped
		if why == "" && lookups.firstErr != nil {
			why = lookups.firstErr.Error()
		}
		out.Notes = append(out.Notes, fmt.Sprintf("name left blank for %d item(s): %s; use wow_get_item for the name", blank, why))
	}
	return out, nil
}

type itemResult struct {
	item *Item
	err  error
}

// items looks up distinct items through fanOut. Ids the fan-out did not
// reach (it stopped early) are absent from the map.
func (s *Service) items(ctx context.Context, ids []int64) (map[int64]itemResult, fanResult) {
	seen := map[int64]bool{}
	uniq := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	results := make([]itemResult, len(uniq))
	r := fanOut(ctx, len(uniq), func(ctx context.Context, i int) error {
		it, err := s.Item(ctx, uniq[i])
		if err != nil && ctx.Err() != nil {
			return err // cut off: leave the result empty, so it reads as not looked up
		}
		results[i] = itemResult{it, err} // one writer per index; read after fanOut returns
		return err
	})
	out := make(map[int64]itemResult, len(uniq))
	for i, id := range uniq {
		if results[i].item != nil || results[i].err != nil {
			out[id] = results[i]
		}
	}
	return out, r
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
	HouseID      int64        `json:"house_id"`
	HouseLabel   string       `json:"house_label,omitempty" jsonschema:"faction and realm type of the house"`
	SnapshotTime string       `json:"snapshot_time,omitempty" jsonschema:"newest snapshot Last-Modified (RFC 3339)"`
	Flips        []VendorFlip `json:"flips" jsonschema:"largest profit per unit first"`
	Skipped      []Skipped    `json:"skipped" jsonschema:"goods with an unknown vendor or market price"`
	Notes        []string     `json:"notes,omitempty"`
}

// VendorFlips compares the curated vendor goods' vendor prices (item API,
// cached 24 h) with their market price after the cut.
func (s *Service) VendorFlips(ctx context.Context, rulesetID, houseID, minProfit int64, limit int) (*VendorFlips, error) {
	if err := validateRange("min_profit_copper", minProfit, 0, MaxProfitCopper); err != nil {
		return nil, err
	}
	if err := validateRange("limit", int64(limit), 1, 60); err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(s.vendorGoods))
	for _, g := range s.vendorGoods {
		ids = append(ids, g.ID)
	}
	items, lookups := s.items(ctx, ids)
	out := &VendorFlips{HouseID: houseID, HouseLabel: HouseLabel(houseID), SnapshotTime: m.newestSnapshot(), Flips: []VendorFlip{}, Skipped: []Skipped{}, Notes: m.notes}
	if lookups.stopped != "" {
		out.Notes = append(out.Notes, lookups.notes("vendor price lookups")...)
	}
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
		case res.item == nil && res.err == nil:
			skip("not looked up (stopped early: " + cmp.Or(lookups.stopped, "unknown reason") + ")")
			continue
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
