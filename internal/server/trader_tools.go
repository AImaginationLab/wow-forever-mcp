package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

type priceRecipeIn struct {
	RecipeID  int64 `json:"recipe_id" jsonschema:"recipe id, e.g. from wow_get_character_professions"`
	HouseID   int64 `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID int64 `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
	Crafts    int64 `json:"crafts,omitempty" jsonschema:"number of crafts, 1-200 (default 1)"`
}

type charHouseIn struct {
	Character  string `json:"character" jsonschema:"character as name-surname"`
	HouseID    int64  `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID  int64  `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
	Limit      int    `json:"limit,omitempty" jsonschema:"how many results to return"`
	MaxRecipes int    `json:"max_recipes,omitempty" jsonschema:"known recipes to consider, 1-200 (default 100); lowest ids first"`
}

type depthIn struct {
	ItemID    int64 `json:"item_id" jsonschema:"item id"`
	HouseID   int64 `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID int64 `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
	Quantity  int64 `json:"quantity,omitempty" jsonschema:"optional: units to price buying, 1-100000"`
}

type dealsIn struct {
	HouseID         int64   `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID       int64   `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
	MaxRatio        float64 `json:"max_ratio,omitempty" jsonschema:"a deal is priced at most this share of the market price, 0.1-0.95 (default 0.7)"`
	MinProfitCopper int64   `json:"min_profit_copper,omitempty" jsonschema:"smallest profit to report, in copper (default 10000 = 1g)"`
	Limit           int     `json:"limit,omitempty" jsonschema:"1-25 (default 15)"`
}

type flipsIn struct {
	HouseID         int64 `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID       int64 `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
	MinProfitCopper int64 `json:"min_profit_copper,omitempty" jsonschema:"smallest profit per unit, in copper (default 1)"`
	Limit           int   `json:"limit,omitempty" jsonschema:"1-60 (default 25)"`
}

type faireIn struct {
	HouseID   int64  `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID int64  `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
	Today     string `json:"today,omitempty" jsonschema:"YYYY-MM-DD; defaults to the current date in UTC"`
}

func (h *handlers) registerTrader(s *mcp.Server) {
	houseRuleset := func(sc *jsonschema.Schema) { idProp(sc, "house_id"); rulesetProp(sc) }

	addTool(s, h.log, "wow_price_recipe", "Price a recipe",
		"Honest profit of crafting a recipe on one house: each reagent's cost to buy (cheapest listings first, with short_by), the product at its market price after the 5% auction house cut, cost, revenue, profit and margin. A reagent not on the auction house makes profit null, never guessed.",
		func(sc *jsonschema.Schema) {
			idProp(sc, "recipe_id")
			houseRuleset(sc)
			intRange(sc, "crafts", 1, wow.MaxCrafts, 1)
		}, h.priceRecipe)

	addTool(s, h.log, "wow_character_crafts", "Rank a character's crafts",
		"Rank a character's known recipes by profit for one craft on one house (unknown profit last), with the product's listed quantity as a liquidity hint. The first call can take a while: recipe lookups are rate limited, then cached for 24 hours.",
		func(sc *jsonschema.Schema) {
			characterProp(sc)
			houseRuleset(sc)
			intRange(sc, "limit", 1, 50, 15)
			intRange(sc, "max_recipes", 1, wow.MaxRecipes, 100)
		}, h.characterCrafts)

	addTool(s, h.log, "wow_market_depth", "Market depth",
		"An item's order book on one house: up to 10 price tiers with cumulative quantity, total listed, auctions, cheapest and market price, the cost to buy a quantity, and a suggested list price 1 copper under the market with its net after the 5% cut.",
		func(sc *jsonschema.Schema) {
			idProp(sc, "item_id")
			houseRuleset(sc)
			intRange(sc, "quantity", 1, wow.MaxQuantity, nil)
		}, h.marketDepth)

	addTool(s, h.log, "wow_find_deals", "Find deals",
		"Scan every item on one house for listings at or below max_ratio x market price, and the profit of buying them and relisting at the market price after the 5% cut. Uses the hourly snapshot only. Listings can be wrong or bait; check in game before buying.",
		func(sc *jsonschema.Schema) {
			houseRuleset(sc)
			numRange(sc, "max_ratio", 0.1, 0.95, 0.7)
			intRange(sc, "min_profit_copper", 0, float64(wow.MaxProfitCopper), 10000)
			intRange(sc, "limit", 1, 25, 15)
		}, h.findDeals)

	addTool(s, h.log, "wow_vendor_flips", "Vendor flips",
		"Everyday goods that NPC vendors sell (dyes, vials, threads, flux, spices...) priced against the auction house: vendor price per unit, market price, profit per unit after the 5% cut, listed quantity and vendor type. The first call looks up about 60 items (cached 24 hours).",
		func(sc *jsonschema.Schema) {
			houseRuleset(sc)
			intRange(sc, "min_profit_copper", 0, float64(wow.MaxProfitCopper), 1)
			intRange(sc, "limit", 1, 60, 25)
		}, h.vendorFlips)

	addTool(s, h.log, "wow_darkmoon_faire", "Darkmoon Faire",
		"The current or next Darkmoon Faire (dates estimated from the community schedule) and, on one house, each Darkmoon deck's verdict (Build / Buy the deck / No profit after the 5% AH cut) and each ticket turn-in's cost per ticket.",
		func(sc *jsonschema.Schema) {
			houseRuleset(sc)
			p := sc.Properties["today"]
			p.Pattern = `^\d{4}-\d{2}-\d{2}$`
		}, h.darkmoonFaire)

	addTool(s, h.log, "wow_profession_materials", "Profession materials",
		"Auction house items that matter to a character's professions: the reagents of their known recipes with cheapest and market price, listed quantity, how many recipes use each, and a deal flag when the cheapest listing is at most 70% of the market price. Deals first.",
		func(sc *jsonschema.Schema) {
			characterProp(sc)
			houseRuleset(sc)
			intRange(sc, "max_recipes", 1, wow.MaxRecipes, 100)
			intRange(sc, "limit", 1, 100, 40)
		}, h.professionMaterials)
}

func orDefault[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

func moneyText(m *wow.Money) string {
	if m == nil {
		return "unknown"
	}
	return m.Text
}

func (h *handlers) priceRecipe(ctx context.Context, in priceRecipeIn) (*wow.RecipePrice, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	p, err := h.svc.PriceRecipe(ctx, ruleset(in.RulesetID), house, in.RecipeID, orDefault(in.Crafts, 1))
	if err != nil {
		return nil, "", err
	}
	sum := fmt.Sprintf("%s x%d on house %d: cost %s, revenue after cut %s, profit %s.", p.Name, p.Crafts, p.HouseID,
		moneyText(p.Cost), moneyText(p.RevenueAfterCut), moneyText(p.Profit))
	if p.Profit == nil {
		sum += " Profit is unknown: " + strings.Join(p.Reasons, "; ") + "."
	}
	return p, sum, nil
}

func (h *handlers) characterCrafts(ctx context.Context, in charHouseIn) (*wow.Crafts, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	c, err := h.svc.CharacterCrafts(ctx, in.Character, ruleset(in.RulesetID), house, orDefault(in.Limit, 15), orDefault(in.MaxRecipes, 100))
	if err != nil {
		return nil, "", err
	}
	parts := []string{}
	for _, cr := range c.Crafts[:min(5, len(c.Crafts))] {
		parts = append(parts, fmt.Sprintf("%s %s (%d listed)", cr.Name, moneyText(cr.Profit), cr.ProductListed))
	}
	return c, fmt.Sprintf("%s: %d recipes priced on house %d (%d skipped over max_recipes). Best profit per craft: %s.",
		c.Character, c.RecipesConsidered, c.HouseID, c.RecipesSkipped, orDash(strings.Join(parts, "; "))), nil
}

func (h *handlers) marketDepth(ctx context.Context, in depthIn) (*wow.Depth, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	d, err := h.svc.MarketDepth(ctx, ruleset(in.RulesetID), house, in.ItemID, in.Quantity)
	if err != nil {
		return nil, "", err
	}
	if d.Listed == 0 {
		return d, fmt.Sprintf("Item %d %s is not listed on house %d.", d.ItemID, d.Name, d.HouseID), nil
	}
	sum := fmt.Sprintf("Item %d %s on house %d: %d listed in %d auction(s), cheapest %s, market %s.",
		d.ItemID, d.Name, d.HouseID, d.Listed, d.Auctions, moneyText(d.Cheapest), moneyText(d.Market))
	if b := d.Buy; b != nil {
		sum += fmt.Sprintf(" Buying %d costs %s (avg %s, up to %s, short by %d).", b.Quantity, b.Total.Text, b.AvgUnit.Text, b.MaxUnit.Text, b.ShortBy)
	}
	if l := d.SuggestedListPrice; l != nil {
		sum += fmt.Sprintf(" Suggested list price %s (nets %s after the cut).", l.Unit.Text, l.NetAfterCut.Text)
	}
	return d, sum, nil
}

func (h *handlers) findDeals(ctx context.Context, in dealsIn) (*wow.Deals, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	// Omitted arguments get their schema defaults from the SDK, so a zero
	// min_profit_copper here was sent on purpose.
	d, err := h.svc.FindDeals(ctx, ruleset(in.RulesetID), house, orDefault(in.MaxRatio, 0.7), in.MinProfitCopper, orDefault(in.Limit, 15))
	if err != nil {
		return nil, "", err
	}
	parts := []string{}
	for _, x := range d.Deals[:min(5, len(d.Deals))] {
		parts = append(parts, fmt.Sprintf("%d %s: %d at %s, profit %s", x.ItemID, x.Name, x.Units, x.Cheapest.Text, x.Profit.Text))
	}
	return d, fmt.Sprintf("%d deal(s) on house %d from %d items scanned: %s. %s", len(d.Deals), d.HouseID, d.ItemsScanned,
		orDash(strings.Join(parts, "; ")), d.Warning), nil
}

func (h *handlers) vendorFlips(ctx context.Context, in flipsIn) (*wow.VendorFlips, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	f, err := h.svc.VendorFlips(ctx, ruleset(in.RulesetID), house, in.MinProfitCopper, orDefault(in.Limit, 25))
	if err != nil {
		return nil, "", err
	}
	parts := []string{}
	for _, x := range f.Flips[:min(5, len(f.Flips))] {
		parts = append(parts, fmt.Sprintf("%s: buy %s, profit %s each (%d listed)", x.Name, x.VendorPricePerUnit.Text, x.ProfitPerUnit.Text, x.Listed))
	}
	return f, fmt.Sprintf("%d vendor flip(s) on house %d (%d goods skipped): %s.", len(f.Flips), f.HouseID, len(f.Skipped),
		orDash(strings.Join(parts, "; "))), nil
}

// parseToday reads an optional YYYY-MM-DD date; empty means the current UTC time.
func parseToday(s string) (time.Time, error) {
	if s == "" {
		return time.Now().UTC(), nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < 2004 || t.Year() > 2100 {
		return time.Time{}, fmt.Errorf("today must be a date as YYYY-MM-DD between 2004 and 2100 (got %q)", wow.Clean(s, 40))
	}
	return t, nil
}

func (h *handlers) darkmoonFaire(ctx context.Context, in faireIn) (*wow.Faire, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	today, err := parseToday(in.Today)
	if err != nil {
		return nil, "", err
	}
	f, err := h.svc.DarkmoonFaire(ctx, ruleset(in.RulesetID), house, today)
	if err != nil {
		return nil, "", err
	}
	decks := []string{}
	for _, d := range f.Decks {
		decks = append(decks, fmt.Sprintf("%s: %s (net %s)", d.Name, d.Verdict, moneyText(d.Net)))
	}
	ticket := "no turn-in is priced"
	if len(f.TurnIns) > 0 && f.TurnIns[0].PerTicket != nil {
		ticket = fmt.Sprintf("cheapest tickets: %s at %s each", f.TurnIns[0].Name, f.TurnIns[0].PerTicket.Text)
	}
	s := f.Schedule
	return f, fmt.Sprintf("Darkmoon Faire (%s): %s in %s, open %s to %s. House %d decks: %s. %s.",
		s.Label, s.Status, s.Location, s.Opens, s.Closes, f.HouseID, orDash(strings.Join(decks, "; ")), ticket), nil
}

func (h *handlers) professionMaterials(ctx context.Context, in charHouseIn) (*wow.Materials, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	m, err := h.svc.ProfessionMaterials(ctx, in.Character, ruleset(in.RulesetID), house, orDefault(in.MaxRecipes, 100), orDefault(in.Limit, 40))
	if err != nil {
		return nil, "", err
	}
	deals, parts := 0, []string{}
	for _, x := range m.Materials {
		if x.Deal {
			deals++
		}
		if len(parts) < 5 {
			parts = append(parts, fmt.Sprintf("%s (used by %d, cheapest %s, market %s)", x.Name, x.UsedBy, moneyText(x.Cheapest), moneyText(x.Market)))
		}
	}
	return m, fmt.Sprintf("%s: %d materials from %d recipes on house %d, %d deal(s). %s.", m.Character, len(m.Materials),
		m.RecipesConsidered, m.HouseID, deals, orDash(strings.Join(parts, "; "))), nil
}
