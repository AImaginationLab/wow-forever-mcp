package wow

import (
	"context"
	"fmt"
	"math"
)

// Trader limits and constants.
const (
	MaxCrafts   = 200
	MaxRecipes  = 200
	MaxQuantity = 100_000
	// DealRatio marks a listing as a deal when its unit price is at most this
	// share of the market price.
	DealRatio = 0.7
	// NotOnAH explains an unknown reagent price.
	NotOnAH = "Not on the auction house: bought from a vendor or gathered"
)

// ReagentCost is what one reagent costs to buy on the auction house.
type ReagentCost struct {
	ItemID   int64  `json:"item"`
	Name     string `json:"name"`
	Qty      int64  `json:"qty" jsonschema:"units needed for all crafts"`
	UnitCost *Money `json:"unit_cost,omitempty" jsonschema:"average unit price paid, cheapest listings first; null when unknown"`
	Total    *Money `json:"total,omitempty" jsonschema:"null when the price is unknown"`
	ShortBy  int64  `json:"short_by,omitempty" jsonschema:"units missing from the auction house"`
	Status   string `json:"status" jsonschema:"priced, short (not enough listed) or unknown (not listed)"`
	Note     string `json:"note,omitempty"`

	Overshoot bool `json:"-"` // the plan buys more than needed (whole auctions)
}

// ProductValue is what the crafted items sell for.
type ProductValue struct {
	ItemID     int64  `json:"item"`
	Name       string `json:"name"`
	Quantity   int64  `json:"quantity" jsonschema:"items made: crafted quantity (minimum) x crafts"`
	MarketUnit *Money `json:"market_unit_price,omitempty" jsonschema:"null when not listed"`
	Listed     int64  `json:"listed_quantity" jsonschema:"units listed now: a liquidity hint"`
}

// RecipePrice is the honest profit of crafting a recipe and selling the
// product at its market price after the auction house cut.
type RecipePrice struct {
	RecipeID        int64         `json:"recipe_id"`
	Name            string        `json:"name"`
	HouseID         int64         `json:"house_id"`
	Crafts          int64         `json:"crafts"`
	Reagents        []ReagentCost `json:"reagents"`
	Product         *ProductValue `json:"product,omitempty"`
	Cost            *Money        `json:"cost,omitempty" jsonschema:"null when any reagent cost is unknown"`
	RevenueAfterCut *Money        `json:"revenue_after_cut,omitempty" jsonschema:"product market price x quantity, minus the 5% auction house cut"`
	Profit          *Money        `json:"profit,omitempty" jsonschema:"null when cost or revenue is unknown; never guessed"`
	MarginPct       *float64      `json:"margin_pct,omitempty" jsonschema:"profit / cost x 100; null when cost is unknown or zero"`
	Reasons         []string      `json:"reasons,omitempty" jsonschema:"why profit is null"`
	Notes           []string      `json:"notes,omitempty"`
}

func validateRange(name string, v, lo, hi int64) error {
	if v < lo || v > hi {
		return fmt.Errorf("%s must be between %d and %d (got %d)", name, lo, hi, v)
	}
	return nil
}

// PriceRecipe prices a recipe on one house for a number of crafts.
func (s *Service) PriceRecipe(ctx context.Context, rulesetID, houseID, recipeID, crafts int64) (*RecipePrice, error) {
	if err := validateRange("crafts", crafts, 1, MaxCrafts); err != nil {
		return nil, err
	}
	r, err := s.Recipe(ctx, recipeID)
	if err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	p := m.priceRecipe(r, crafts)
	p.Notes = m.notes
	return &p, nil
}

// priceRecipe is the pure pricing step, shared by several tools.
func (m *market) priceRecipe(r *Recipe, crafts int64) RecipePrice {
	p := RecipePrice{RecipeID: r.ID, Name: r.Name, HouseID: m.houseID, Crafts: crafts, Reagents: []ReagentCost{}}
	var cost int64
	costKnown := true
	for _, rg := range r.Reagents {
		rc := ReagentCost{ItemID: rg.ID, Name: rg.Name, Qty: rg.Quantity * crafts}
		c := m.book(rg.ID).CostToBuy(rc.Qty)
		switch {
		case c.Bought == 0:
			rc.Status, rc.ShortBy, rc.Note = "unknown", rc.Qty, NotOnAH
			p.Reasons = append(p.Reasons, fmt.Sprintf("%s: %s", rg.Name, NotOnAH))
			costKnown = false
		case !c.Known():
			rc.Status, rc.ShortBy = "short", c.ShortBy
			rc.Note = fmt.Sprintf("only %d of %d listed; the total covers what is listed", c.Bought, rc.Qty)
			rc.UnitCost, rc.Total = ptr(NewMoney(c.AvgUnit)), ptr(NewMoney(c.Total))
			p.Reasons = append(p.Reasons, fmt.Sprintf("%s: only %d of %d listed", rg.Name, c.Bought, rc.Qty))
			costKnown = false
		default:
			rc.Status = "priced"
			rc.UnitCost, rc.Total = ptr(NewMoney(c.AvgUnit)), ptr(NewMoney(c.Total))
			cost += c.Total
			if c.Bought > rc.Qty {
				rc.Overshoot = true
				rc.Note = overshootNote(c.Bought, rc.Qty)
			}
		}
		p.Reagents = append(p.Reagents, rc)
	}
	if costKnown {
		p.Cost = ptr(NewMoney(cost))
	}

	var revenue *int64
	if prod := r.Product(); prod == nil {
		p.Reasons = append(p.Reasons, "the recipe makes no item to sell")
	} else {
		book := m.book(prod.ID)
		pv := &ProductValue{ItemID: prod.ID, Name: prod.Name, Quantity: craftedMin(r) * crafts, Listed: book.Quantity()}
		if unit, ok := book.Market(); ok {
			pv.MarketUnit = ptr(NewMoney(unit))
			revenue = ptr(afterCut(unit * pv.Quantity))
			p.RevenueAfterCut = ptr(NewMoney(*revenue))
		} else {
			p.Reasons = append(p.Reasons, fmt.Sprintf("%s is not on the auction house, so it has no market price", prod.Name))
		}
		p.Product = pv
	}

	if p.Cost != nil && revenue != nil {
		profit := *revenue - cost
		p.Profit = ptr(NewMoney(profit))
		if cost > 0 {
			p.MarginPct = ptr(math.Round(float64(profit)/float64(cost)*1000) / 10)
		}
	}
	return p
}

// overshootNote explains a plan that buys more units than needed.
func overshootNote(bought, needed int64) string {
	return fmt.Sprintf("the cheapest plan buys whole auctions: %d units for %d needed", bought, needed)
}

// craftedMin is the minimum number of items one craft makes, at least 1.
func craftedMin(r *Recipe) int64 { return max(1, int64(math.Floor(r.CraftedQuantity.Min))) }

func ptr[T any](v T) *T { return &v }
