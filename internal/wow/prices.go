package wow

import (
	"context"

	"github.com/AImaginationLab/wow-forever-mcp/internal/orderbook"
)

// ItemPrice is one item's prices on one house.
type ItemPrice struct {
	ItemID       int64  `json:"item_id"`
	Listed       bool   `json:"listed" jsonschema:"false when nothing with a buyout price is listed"`
	Cheapest     *Money `json:"cheapest_unit_price,omitempty" jsonschema:"lowest price per unit"`
	Market       *Money `json:"market_unit_price,omitempty" jsonschema:"price per unit once the cheapest 5% of units are bought; ignores one-off cheap listings"`
	Median       *Money `json:"median_unit_price,omitempty" jsonschema:"median price per unit, weighted by quantity"`
	Quantity     int64  `json:"quantity_listed"`
	Auctions     int64  `json:"auctions"`
	Source       string `json:"source" jsonschema:"commodities, auctions, both or none"`
	SnapshotTime string `json:"snapshot_time,omitempty" jsonschema:"Last-Modified of the newest snapshot listing the item (RFC 3339)"`
}

// Prices is the answer of wow_get_auction_prices.
type Prices struct {
	RulesetID           int64       `json:"ruleset_id"`
	HouseID             int64       `json:"house_id"`
	Items               []ItemPrice `json:"items"`
	CommoditiesSnapshot string      `json:"commodities_snapshot,omitempty" jsonschema:"Last-Modified of the commodities snapshot (RFC 3339)"`
	AuctionsSnapshot    string      `json:"auctions_snapshot,omitempty" jsonschema:"Last-Modified of the regular auctions snapshot (RFC 3339)"`
	Notes               []string    `json:"notes,omitempty"`
}

func money(v int64, ok bool) *Money {
	if !ok {
		return nil
	}
	m := NewMoney(v)
	return &m
}

// AuctionPrices prices up to 25 items on one house from the hourly
// snapshots of commodities and regular auctions. Listings without a buyout
// are ignored; a regular auction's unit price is buyout / quantity.
func (s *Service) AuctionPrices(ctx context.Context, rulesetID, houseID int64, itemIDs []int64) (*Prices, error) {
	ids, err := NormalizeItemIDs(itemIDs)
	if err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	out := &Prices{
		RulesetID: rulesetID, HouseID: houseID, Items: make([]ItemPrice, 0, len(ids)),
		CommoditiesSnapshot: stamp(m.commodities.modified), AuctionsSnapshot: stamp(m.auctions.modified),
		Notes: m.notes,
	}
	for _, id := range ids {
		out.Items = append(out.Items, m.price(id))
	}
	return out, nil
}

func (m *market) price(id int64) ItemPrice {
	b := m.book(id)
	p := ItemPrice{ItemID: id, Listed: len(b) > 0, Source: m.source(id), Quantity: b.Quantity(), Auctions: b.Auctions()}
	p.Cheapest = money(b.Cheapest())
	p.Market = money(b.Market())
	p.Median = money(b.Median())
	p.SnapshotTime = m.snapshotTime(id)
	return p
}

// snapshotTime is the newest Last-Modified among the snapshots listing id.
func (m *market) snapshotTime(id int64) string {
	var newest *snapshot
	for _, sn := range []*snapshot{m.commodities, m.auctions} {
		if _, ok := sn.books[id]; ok && (newest == nil || sn.modified.After(newest.modified)) {
			newest = sn
		}
	}
	if newest == nil {
		return ""
	}
	return stamp(newest.modified)
}

// newestSnapshot is the newer Last-Modified of the two snapshots; empty when
// neither has one.
func (m *market) newestSnapshot() string {
	newest := m.commodities.modified
	if m.auctions.modified.After(newest) {
		newest = m.auctions.modified
	}
	return stamp(newest)
}

// afterCut is a convenience for money after the auction house cut.
func afterCut(x int64) int64 { return orderbook.AfterCut(x) }
