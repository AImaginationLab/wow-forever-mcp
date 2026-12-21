package wow

import (
	"context"
	"math"
)

const maxDepthTiers = 10

// DepthTier is one price level of the order book.
type DepthTier struct {
	UnitPrice  Money `json:"unit_price"`
	Quantity   int64 `json:"quantity"`
	Cumulative int64 `json:"cumulative" jsonschema:"units at this price or cheaper"`
}

// BuyCost is the cost of buying a quantity, cheapest listings first.
type BuyCost struct {
	Quantity int64  `json:"quantity"`
	Bought   int64  `json:"bought"`
	Total    Money  `json:"total"`
	AvgUnit  Money  `json:"avg_unit_price"`
	MaxUnit  Money  `json:"highest_unit_price"`
	ShortBy  int64  `json:"short_by" jsonschema:"units missing when not enough is listed"`
	Note     string `json:"note,omitempty"`
}

// ListSuggestion is a price to undercut the market by 1 copper.
type ListSuggestion struct {
	Unit            Money `json:"unit_price" jsonschema:"1 copper under the market price, never below 1c"`
	NetAfterCut     Money `json:"net_after_cut" jsonschema:"what one unit brings after the 5% cut"`
	ListedAtOrBelow int64 `json:"listed_at_or_below" jsonschema:"units already listed at or below this price"`
}

// Depth is an item's order book on one house.
type Depth struct {
	ItemID             int64           `json:"item_id"`
	Name               string          `json:"name,omitempty"`
	Quality            string          `json:"quality,omitempty"`
	HouseID            int64           `json:"house_id"`
	HouseLabel         string          `json:"house_label,omitempty" jsonschema:"faction and realm type of the house"`
	Tiers              []DepthTier     `json:"tiers" jsonschema:"up to 10 cheapest price levels"`
	Listed             int64           `json:"listed_quantity"`
	Auctions           int64           `json:"auctions"`
	Cheapest           *Money          `json:"cheapest_unit_price,omitempty"`
	Market             *Money          `json:"market_unit_price,omitempty"`
	Buy                *BuyCost        `json:"cost_to_buy,omitempty"`
	SuggestedListPrice *ListSuggestion `json:"suggested_list_price,omitempty"`
	SnapshotTime       string          `json:"snapshot_time,omitempty"`
	Notes              []string        `json:"notes,omitempty"`
}

// MarketDepth shows the order book of one item, the cost to buy a quantity
// (0 = skip) and a suggested list price.
func (s *Service) MarketDepth(ctx context.Context, rulesetID, houseID, itemID, quantity int64) (*Depth, error) {
	if err := ValidateID("item_id", itemID); err != nil {
		return nil, err
	}
	if quantity != 0 {
		if err := validateRange("quantity", quantity, 1, MaxQuantity); err != nil {
			return nil, err
		}
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	book := m.book(itemID)
	d := &Depth{ItemID: itemID, HouseID: houseID, HouseLabel: HouseLabel(houseID), Tiers: []DepthTier{}, Listed: book.Quantity(),
		Auctions: book.Auctions(), SnapshotTime: m.snapshotTime(itemID), Notes: m.notes}
	if it, err := s.Item(ctx, itemID); err == nil {
		d.Name, d.Quality = it.Name, it.Quality
	}
	var cum int64
	for _, t := range book.Top(maxDepthTiers) {
		cum += t.Qty
		d.Tiers = append(d.Tiers, DepthTier{UnitPrice: NewMoney(t.Unit), Quantity: t.Qty, Cumulative: cum})
	}
	d.Cheapest = money(book.Cheapest())
	market, ok := book.Market()
	d.Market = money(market, ok)
	if quantity > 0 && len(book) > 0 {
		c := book.CostToBuy(quantity)
		d.Buy = &BuyCost{Quantity: quantity, Bought: c.Bought, Total: NewMoney(c.Total), AvgUnit: NewMoney(c.AvgUnit),
			MaxUnit: NewMoney(c.MaxUnit), ShortBy: c.ShortBy}
		switch {
		case c.ShortBy > 0:
			d.Buy.Note = "not enough listed: the total covers what is listed"
		case c.Bought > quantity:
			d.Buy.Note = overshootNote(c.Bought, quantity)
		}
	}
	if ok {
		unit := max(market-1, 1)
		atOrBelow, _ := book.AtOrBelow(unit)
		d.SuggestedListPrice = &ListSuggestion{Unit: NewMoney(unit), NetAfterCut: NewMoney(afterCut(unit)), ListedAtOrBelow: atOrBelow}
	}
	return d, nil
}

// dealThreshold is the highest unit price that counts as a deal.
func dealThreshold(market int64, ratio float64) int64 {
	return int64(math.Floor(float64(market) * ratio))
}
