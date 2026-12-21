package wow

import (
	"cmp"
	"context"
	"slices"
)

// CraftRank is one recipe in a character's ranking.
type CraftRank struct {
	RecipeID        int64    `json:"recipe_id"`
	Name            string   `json:"name"`
	Product         string   `json:"product,omitempty"`
	ProductListed   int64    `json:"product_listed" jsonschema:"units of the product listed now: a liquidity hint"`
	Cost            *Money   `json:"cost,omitempty"`
	ProductItemID   int64    `json:"product_item_id,omitempty"`
	RevenueAfterCut *Money   `json:"revenue_after_cut,omitempty"`
	Profit          *Money   `json:"profit,omitempty" jsonschema:"for one craft; null when unknown"`
	MarginPct       *float64 `json:"margin_pct,omitempty"`
	Reason          string   `json:"reason,omitempty" jsonschema:"why profit is null"`
	Note            string   `json:"note,omitempty" jsonschema:"e.g. a reagent only sold in whole auctions larger than needed"`
}

// Crafts is a character's recipes ranked by profit for one craft.
type Crafts struct {
	Character         string      `json:"character"`
	HouseID           int64       `json:"house_id"`
	HouseLabel        string      `json:"house_label,omitempty" jsonschema:"faction and realm type of the house"`
	SnapshotTime      string      `json:"snapshot_time,omitempty" jsonschema:"newest snapshot Last-Modified (RFC 3339)"`
	Crafts            []CraftRank `json:"crafts" jsonschema:"best profit first; unknown profit last"`
	RecipesConsidered int         `json:"recipes_considered"`
	RecipesSkipped    int         `json:"recipes_skipped" jsonschema:"known recipes over max_recipes, not priced"`
	Notes             []string    `json:"notes,omitempty"`
}

// recipeSet fetches a character's known recipes (capped) with a few workers.
// Lookups that fail, or that a stop leaves undone, are reported in notes; the
// rest are still used.
func (s *Service) recipeSet(ctx context.Context, character string, maxRecipes int) (slug string, recipes []*Recipe, considered, skipped int, notes []string, err error) {
	if err := validateRange("max_recipes", int64(maxRecipes), 1, MaxRecipes); err != nil {
		return "", nil, 0, 0, nil, err
	}
	profs, err := s.Professions(ctx, character)
	if err != nil {
		return "", nil, 0, 0, nil, err
	}
	refs, skipped := profs.knownRecipes(maxRecipes)
	out := make([]*Recipe, len(refs))
	res := fanOut(ctx, len(refs), func(ctx context.Context, i int) error {
		r, err := s.Recipe(ctx, refs[i].ID)
		out[i] = r // each index is written by one worker; read after fanOut returns
		return err
	})
	notes = res.notes("recipe lookups")
	for _, r := range out {
		if r != nil {
			recipes = append(recipes, r)
		}
	}
	return profs.Character, recipes, len(refs), skipped, notes, nil
}

// CharacterCrafts ranks a character's known recipes by profit for one craft.
func (s *Service) CharacterCrafts(ctx context.Context, character string, rulesetID, houseID int64, limit, maxRecipes int) (*Crafts, error) {
	if err := validateRange("limit", int64(limit), 1, 50); err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	slug, recipes, considered, skipped, notes, err := s.recipeSet(ctx, character, maxRecipes)
	if err != nil {
		return nil, err
	}
	out := &Crafts{Character: slug, HouseID: houseID, HouseLabel: HouseLabel(houseID), SnapshotTime: m.newestSnapshot(), Crafts: []CraftRank{}, RecipesConsidered: considered,
		RecipesSkipped: skipped, Notes: append(m.notes, notes...)}
	ranks := make([]CraftRank, 0, len(recipes))
	for _, r := range recipes {
		p := m.priceRecipe(r, 1)
		cr := CraftRank{RecipeID: r.ID, Name: r.Name, Cost: p.Cost, RevenueAfterCut: p.RevenueAfterCut, Profit: p.Profit, MarginPct: p.MarginPct}
		if p.Product != nil {
			cr.Product, cr.ProductListed, cr.ProductItemID = p.Product.Name, p.Product.Listed, p.Product.ItemID
		}
		if p.Profit == nil && len(p.Reasons) > 0 {
			cr.Reason = p.Reasons[0]
		}
		for _, rg := range p.Reagents {
			if rg.Overshoot {
				cr.Note = rg.Name + ": " + rg.Note
				break
			}
		}
		ranks = append(ranks, cr)
	}
	slices.SortStableFunc(ranks, func(a, b CraftRank) int {
		switch {
		case a.Profit == nil && b.Profit == nil:
			return cmp.Compare(a.RecipeID, b.RecipeID)
		case a.Profit == nil:
			return 1
		case b.Profit == nil:
			return -1
		}
		return cmp.Or(cmp.Compare(b.Profit.Copper, a.Profit.Copper), cmp.Compare(a.RecipeID, b.RecipeID))
	})
	out.Crafts = ranks[:min(limit, len(ranks))]
	return out, nil
}

// Material is one reagent that a character's recipes use.
type Material struct {
	ItemID    int64    `json:"item_id"`
	Name      string   `json:"name"`
	Cheapest  *Money   `json:"cheapest_unit_price,omitempty"`
	Market    *Money   `json:"market_unit_price,omitempty"`
	Listed    int64    `json:"listed_quantity"`
	UsedBy    int      `json:"used_by_recipes" jsonschema:"how many of the character's recipes use it"`
	Recipes   []string `json:"recipes" jsonschema:"up to 3 of those recipe names"`
	Deal      bool     `json:"deal" jsonschema:"the cheapest listing is at most 70% of the market price"`
	DealUnits int64    `json:"deal_units,omitempty" jsonschema:"units listed at or below 70% of the market price"`
}

// Materials lists the auction house items a character's professions use.
type Materials struct {
	Character         string     `json:"character"`
	HouseID           int64      `json:"house_id"`
	HouseLabel        string     `json:"house_label,omitempty" jsonschema:"faction and realm type of the house"`
	SnapshotTime      string     `json:"snapshot_time,omitempty" jsonschema:"newest snapshot Last-Modified (RFC 3339)"`
	Materials         []Material `json:"materials" jsonschema:"deals first, then the most used"`
	RecipesConsidered int        `json:"recipes_considered"`
	RecipesSkipped    int        `json:"recipes_skipped"`
	Notes             []string   `json:"notes,omitempty"`
}

// ProfessionMaterials gathers the reagents of a character's known recipes
// and prices them on one house.
func (s *Service) ProfessionMaterials(ctx context.Context, character string, rulesetID, houseID int64, maxRecipes, limit int) (*Materials, error) {
	if err := validateRange("limit", int64(limit), 1, 100); err != nil {
		return nil, err
	}
	m, err := s.market(ctx, rulesetID, houseID)
	if err != nil {
		return nil, err
	}
	slug, recipes, considered, skipped, notes, err := s.recipeSet(ctx, character, maxRecipes)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*Material{}
	for _, r := range recipes {
		for _, rg := range r.Reagents {
			mat := byID[rg.ID]
			if mat == nil {
				mat = &Material{ItemID: rg.ID, Name: rg.Name, Recipes: []string{}}
				byID[rg.ID] = mat
			}
			mat.UsedBy++
			if len(mat.Recipes) < 3 {
				mat.Recipes = append(mat.Recipes, r.Name)
			}
		}
	}
	mats := make([]Material, 0, len(byID))
	for id, mat := range byID {
		book := m.book(id)
		mat.Listed = book.Quantity()
		cheap, okC := book.Cheapest()
		market, okM := book.Market()
		mat.Cheapest, mat.Market = money(cheap, okC), money(market, okM)
		if okC && okM && float64(cheap) <= DealRatio*float64(market) {
			mat.Deal = true
			mat.DealUnits, _ = book.AtOrBelow(dealThreshold(market, DealRatio))
		}
		mats = append(mats, *mat)
	}
	slices.SortFunc(mats, func(a, b Material) int {
		if a.Deal != b.Deal {
			if a.Deal {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.UsedBy, a.UsedBy), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ItemID, b.ItemID))
	})
	return &Materials{Character: slug, HouseID: houseID, HouseLabel: HouseLabel(houseID), SnapshotTime: m.newestSnapshot(), Materials: mats[:min(limit, len(mats))],
		RecipesConsidered: considered, RecipesSkipped: skipped, Notes: append(m.notes, notes...)}, nil
}
