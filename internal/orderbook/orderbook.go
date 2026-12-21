// Package orderbook is the one place that turns auction listings into
// prices: tiers, cheapest, an honest market price, a weighted median, the
// cost to buy N, and the auction house cut.
//
// A missing, zero or negative price is unknown and is never counted as 0:
// such listings are skipped, and functions report "not known" instead.
package orderbook

import (
	"cmp"
	"slices"
)

// AHCutPercent is the auction house's cut of a sale, in percent.
const AHCutPercent = 5

// MarketPercent is the share of the listed quantity, cheapest first, that
// the market price must cover, so a few one-off cheap listings are ignored.
const MarketPercent = 5

// Tier is every listing at one unit price.
type Tier struct {
	Unit     int64 `json:"unit_price"` // copper per unit, always > 0
	Qty      int64 `json:"quantity"`   // all units, divisible and in lots
	Auctions int64 `json:"auctions"`
	lots     []Lot // regular auctions at this price, smallest first
}

// Lot is a regular (non-commodity) auction: it is bought whole, for its
// exact buyout, even when that is more than needed.
type Lot struct {
	Qty   int64
	Price int64 // the buyout, in copper
}

func (t Tier) lotQty() int64 {
	var n int64
	for _, l := range t.lots {
		n += l.Qty
	}
	return n
}

// Book is an item's tiers, sorted by ascending unit price, one per price.
type Book []Tier

// Builder collects listings for one item.
type Builder struct {
	tiers   []Tier
	skipped int
}

// Add records one listing. A unit price <= 0 is unknown and skipped; a
// quantity <= 0 counts as one unit.
func (b *Builder) Add(unit, qty int64) {
	if unit <= 0 {
		b.skipped++
		return
	}
	b.tiers = append(b.tiers, Tier{Unit: unit, Qty: max(qty, 1), Auctions: 1})
}

// AddLot records a regular auction: qty units for a buyout, bought whole.
// A buyout <= 0 (bid only) is unknown and skipped. Its unit price for
// ranking is buyout / qty rounded down, at least 1 copper.
func (b *Builder) AddLot(buyout, qty int64) {
	if buyout <= 0 {
		b.skipped++
		return
	}
	qty = max(qty, 1)
	b.tiers = append(b.tiers, Tier{Unit: max(buyout/qty, 1), Qty: qty, Auctions: 1, lots: []Lot{{Qty: qty, Price: buyout}}})
}

// Skipped counts listings without a usable price.
func (b *Builder) Skipped() int { return b.skipped }

// Book sorts and merges the listings into tiers.
func (b *Builder) Book() Book { return normalize(b.tiers) }

func normalize(tiers []Tier) Book {
	slices.SortFunc(tiers, func(x, y Tier) int { return cmp.Compare(x.Unit, y.Unit) })
	out := make(Book, 0, len(tiers))
	for _, t := range tiers {
		if n := len(out); n > 0 && out[n-1].Unit == t.Unit {
			out[n-1].Qty += t.Qty
			out[n-1].Auctions += t.Auctions
			out[n-1].lots = append(out[n-1].lots, t.lots...)
			continue
		}
		t.lots = slices.Clone(t.lots) // never share a backing array with an input book
		out = append(out, t)
	}
	for i := range out {
		slices.SortFunc(out[i].lots, func(x, y Lot) int { return cmp.Or(cmp.Compare(x.Qty, y.Qty), cmp.Compare(x.Price, y.Price)) })
	}
	return slices.Clip(out)
}

// Merge combines books (for example commodities and regular auctions)
// without modifying them.
func Merge(books ...Book) Book {
	var all []Tier
	for _, b := range books {
		all = append(all, b...)
	}
	return normalize(all)
}

// Quantity is the total units listed.
func (b Book) Quantity() int64 {
	var n int64
	for _, t := range b {
		n += t.Qty
	}
	return n
}

// Auctions is the number of listings.
func (b Book) Auctions() int64 {
	var n int64
	for _, t := range b {
		n += t.Auctions
	}
	return n
}

// Cheapest is the lowest unit price; ok is false for an empty book.
func (b Book) Cheapest() (int64, bool) {
	if len(b) == 0 {
		return 0, false
	}
	return b[0].Unit, true
}

// Market is the unit price at which the cumulative quantity, cheapest
// first, first reaches max(1, ceil(MarketPercent% of the total)).
func (b Book) Market() (int64, bool) {
	total := b.Quantity()
	if total == 0 {
		return 0, false
	}
	need := max(1, (total*MarketPercent+99)/100)
	return b.unitAt(need), true
}

// Median is the quantity-weighted median unit price.
func (b Book) Median() (int64, bool) {
	total := b.Quantity()
	if total == 0 {
		return 0, false
	}
	return b.unitAt((total + 1) / 2), true
}

// unitAt is the unit price of the tier where the cumulative quantity first
// reaches need.
func (b Book) unitAt(need int64) int64 {
	var cum int64
	for _, t := range b {
		cum += t.Qty
		if cum >= need {
			return t.Unit
		}
	}
	return b[len(b)-1].Unit
}

// Cost is the price of buying units, cheapest first.
type Cost struct {
	Wanted  int64 // units asked for
	Bought  int64 // units bought; can exceed Wanted when a whole lot must be bought
	Total   int64 // copper for the units bought
	AvgUnit int64 // Total / Bought, rounded; 0 if nothing bought
	MaxUnit int64 // the highest unit price paid
	ShortBy int64 // units missing when the book is too thin
}

// Known reports whether every wanted unit could be bought.
func (c Cost) Known() bool { return c.ShortBy == 0 }

// CostToBuy walks the tiers from the cheapest to buy n units. Commodity
// units are divisible; a regular auction (lot) is bought whole at its exact
// buyout. At one price, divisible units go first, then the smallest lots.
func (b Book) CostToBuy(n int64) Cost {
	c := Cost{Wanted: n}
	for _, t := range b {
		if c.Bought >= n {
			break
		}
		if take := min(t.Qty-t.lotQty(), n-c.Bought); take > 0 {
			c.Bought += take
			c.Total += take * t.Unit
			c.MaxUnit = t.Unit
		}
		for _, l := range t.lots {
			if c.Bought >= n {
				break
			}
			c.Bought += l.Qty
			c.Total += l.Price
			c.MaxUnit = t.Unit
		}
	}
	if c.Bought > 0 {
		c.AvgUnit = (c.Total + c.Bought/2) / c.Bought
	}
	c.ShortBy = max(n-c.Bought, 0)
	return c
}

// AtOrBelow counts the units and auctions listed at or below unit.
func (b Book) AtOrBelow(unit int64) (qty, auctions int64) {
	for _, t := range b {
		if t.Unit > unit {
			break
		}
		qty += t.Qty
		auctions += t.Auctions
	}
	return qty, auctions
}

// Top returns at most n of the cheapest tiers.
func (b Book) Top(n int) Book { return b[:min(n, len(b))] }

// AfterCut is what a seller keeps of x copper: round(x × (100 − cut)%),
// computed in integers so large amounts stay exact.
func AfterCut(x int64) int64 {
	keep := int64(100 - AHCutPercent)
	return x/100*keep + (x%100*keep+50)/100
}
