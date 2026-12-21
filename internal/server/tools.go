package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

type housesIn struct {
	RulesetID int64 `json:"ruleset_id,omitempty" jsonschema:"ruleset: 1 PvP (default), 2 Normal, 3 Roleplay, 15 Roleplay PvP"`
}

type searchIn struct {
	Query string `json:"query" jsonschema:"part of an English item name, e.g. linen cloth"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum results, 1-25 (default 10)"`
}

type itemIn struct {
	ItemID int64 `json:"item_id" jsonschema:"item id, e.g. from wow_search_items"`
}

type recipeIn struct {
	RecipeID int64 `json:"recipe_id" jsonschema:"recipe id, e.g. from wow_get_character_professions"`
}

type pricesIn struct {
	ItemIDs   []int64 `json:"item_ids" jsonschema:"1 to 25 item ids"`
	HouseID   int64   `json:"house_id,omitempty" jsonschema:"auction house id (run wow-choose-house to find it); defaults to WOW_DEFAULT_HOUSE when set"`
	RulesetID int64   `json:"ruleset_id,omitempty" jsonschema:"ruleset id (default 1)"`
}

type characterIn struct {
	Character string `json:"character" jsonschema:"character as name-surname, e.g. testy-mctestface (no realm)"`
}

func (h *handlers) registerPhase1(s *mcp.Server) {
	addTool(s, h.log, "wow_find_auction_house", "Find a character's auction house",
		"Find which auction house a character uses, from their faction and ruleset and the community realm-type mapping (a best guess, not official). Returns the faction house, the neutral Blackwater house of the same realm type, and how to make it the default.",
		func(sc *jsonschema.Schema) { characterProp(sc) }, h.findHouse)

	addTool(s, h.log, "wow_list_auction_houses", "List auction houses",
		"List the auction houses of a WoW Forever ruleset: id, name, faction, and an unofficial realm type. Each house is a separate market; use the id as house_id in price tools.",
		func(sc *jsonschema.Schema) { rulesetProp(sc) }, h.listHouses)

	addTool(s, h.log, "wow_search_items", "Search items",
		"Find WoW Forever items by English name, best match first (exact name, then names starting with the query, then names containing every word). Returns id, name, quality, item level and class for at most 25 items.",
		func(sc *jsonschema.Schema) {
			strLen(sc, "query", 2, wow.MaxQueryRunes)
			intRange(sc, "limit", 1, wow.MaxSearch, wow.DefaultSearch)
		}, h.searchItems)

	addTool(s, h.log, "wow_get_item", "Get item",
		"Get one item's details: quality, item level, required level, class, stats, effects, weapon or armor values, vendor buy price per item, vendor stack size and vendor sell price (copper).",
		func(sc *jsonschema.Schema) { idProp(sc, "item_id") }, h.getItem)

	addTool(s, h.log, "wow_get_recipe", "Get recipe",
		"Get a recipe's reagents (id, name, quantity), the item it crafts and how many it makes.",
		func(sc *jsonschema.Schema) { idProp(sc, "recipe_id") }, h.getRecipe)

	addTool(s, h.log, "wow_get_auction_prices", "Get auction prices",
		"Price 1-25 items on one auction house from Blizzard's hourly snapshots (commodities plus regular auctions with a buyout): cheapest, market (ignores the cheapest 5% of units) and quantity-weighted median unit price, quantity listed, number of auctions and snapshot time. Copper plus \"1g 2s 3c\".",
		func(sc *jsonschema.Schema) {
			p := sc.Properties["item_ids"]
			p.MinItems, p.MaxItems = ptr(1), ptr(wow.MaxItemIDs)
			p.Items.Minimum, p.Items.Maximum = ptr(1.0), ptr(float64(wow.MaxID))
			idProp(sc, "house_id")
			rulesetProp(sc)
		}, h.auctionPrices)

	addTool(s, h.log, "wow_get_character", "Get character",
		"Get a public WoW Forever character profile: level, class, race, faction, guild and last login. The API has no bags, bank, gold or mail.",
		func(sc *jsonschema.Schema) { characterProp(sc) }, h.character)

	addTool(s, h.log, "wow_get_character_professions", "Get character professions",
		"Get a character's professions: skill points out of the maximum, and known recipes (id and name).",
		func(sc *jsonschema.Schema) { characterProp(sc) }, h.professions)

	addTool(s, h.log, "wow_get_character_equipment", "Get character equipment",
		"Get a character's equipped items: slot, item id, name, item level, quality, stats and effects.",
		func(sc *jsonschema.Schema) { characterProp(sc) }, h.equipment)

	addTool(s, h.log, "wow_holidays", "Holidays and events",
		"WoW Forever holidays and Darkmoon Faires that are on now or start within the next days (default 90): dates, status, days left or until start, and whether the dates are confirmed. Pure date maths over a hand-kept list; Blizzard has no holiday API. Dates marked unconfirmed are estimates.",
		func(sc *jsonschema.Schema) {
			intRange(sc, "days", 1, wow.MaxHolidayDays, wow.DefaultHolidayDays)
			idProp(sc, "house_id")
			sc.Properties["today"].Pattern = `^\d{4}-\d{2}-\d{2}$`
		}, h.holidays)
}

type holidaysIn struct {
	Today   string `json:"today,omitempty" jsonschema:"YYYY-MM-DD; defaults to the current date in UTC"`
	Days    int    `json:"days,omitempty" jsonschema:"how many days ahead to list, 1-400 (default 90)"`
	HouseID int64  `json:"house_id,omitempty" jsonschema:"optional; only echoed back (defaults to WOW_DEFAULT_HOUSE when set)"`
}

func (h *handlers) holidays(_ context.Context, in holidaysIn) (*wow.Calendar, string, error) {
	today, err := parseToday(in.Today)
	if err != nil {
		return nil, "", err
	}
	c, err := wow.HolidayCalendar(today, orDefault(in.Days, wow.DefaultHolidayDays))
	if err != nil {
		return nil, "", err
	}
	c.HouseID = orDefault(in.HouseID, h.defaultHouse)
	on, next := []string{}, ""
	for _, e := range c.Events {
		switch {
		case e.Status == "open":
			unit := "days"
			if *e.DaysLeft == 1 {
				unit = "day"
			}
			on = append(on, fmt.Sprintf("%s (%d %s left)", e.Name, *e.DaysLeft, unit))
		case next == "":
			next = fmt.Sprintf("%s on %s", e.Name, e.Start)
		}
	}
	if len(on) == 0 {
		on = append(on, "nothing")
	}
	if next == "" {
		next = fmt.Sprintf("nothing in the next %d days", c.Days)
	}
	return c, fmt.Sprintf("On now: %s. Next: %s.", strings.Join(on, ", "), next), nil
}

func (h *handlers) findHouse(ctx context.Context, in characterIn) (*wow.HouseMatch, string, error) {
	m, err := h.svc.FindAuctionHouse(ctx, in.Character)
	if err != nil {
		return nil, "", err
	}
	who := fmt.Sprintf("%s (%s, %s)", m.Name, m.Faction, m.Ruleset)
	if m.House == nil {
		parts := make([]string, 0, len(m.Candidates))
		for _, x := range m.Candidates {
			parts = append(parts, fmt.Sprintf("%d %s", x.ID, x.Name))
		}
		if len(parts) == 0 {
			return m, fmt.Sprintf("%s: no auction house is mapped to this ruleset, and none is known for this faction.", who), nil
		}
		return m, fmt.Sprintf("%s: no auction house is mapped to this ruleset; candidates: %s.", who, strings.Join(parts, ", ")), nil
	}
	s := fmt.Sprintf("%s: %s %d (best guess from the community mapping).", who, m.House.Name, m.House.ID)
	if m.NeutralHouse != nil {
		s += fmt.Sprintf(" Neutral: %s %d.", m.NeutralHouse.Name, m.NeutralHouse.ID)
	}
	return m, s, nil
}

func (h *handlers) listHouses(ctx context.Context, in housesIn) (*wow.Houses, string, error) {
	out, err := h.svc.AuctionHouses(ctx, ruleset(in.RulesetID))
	if err != nil {
		return nil, "", err
	}
	parts := make([]string, 0, len(out.Houses))
	for _, x := range out.Houses {
		parts = append(parts, fmt.Sprintf("%d %s (%s, %s)", x.ID, x.Name, x.Faction, orDash(x.UnofficialRealmType)))
	}
	return out, fmt.Sprintf("Ruleset %d has %d auction houses: %s. %s", out.RulesetID, len(out.Houses), strings.Join(parts, "; "), out.Note), nil
}

func (h *handlers) searchItems(ctx context.Context, in searchIn) (*wow.SearchResult, string, error) {
	out, err := h.svc.SearchItems(ctx, in.Query, in.Limit)
	if err != nil {
		return nil, "", err
	}
	if len(out.Items) == 0 {
		return out, fmt.Sprintf("No items match %q.", out.Query), nil
	}
	parts := make([]string, 0, len(out.Items))
	for _, it := range out.Items {
		parts = append(parts, fmt.Sprintf("%d %s (%s, ilvl %d, %s)", it.ID, it.Name, it.Quality, it.ItemLevel, it.Class))
	}
	return out, fmt.Sprintf("%d item(s) match %q: %s.", len(out.Items), out.Query, strings.Join(parts, "; ")), nil
}

func (h *handlers) getItem(ctx context.Context, in itemIn) (*wow.Item, string, error) {
	it, err := h.svc.Item(ctx, in.ItemID)
	if err != nil {
		return nil, "", err
	}
	buy := "not sold by vendors"
	if it.VendorBuyPricePerItem.Copper > 0 {
		buy = fmt.Sprintf("vendors sell it for %s each (stacks of %d)", it.VendorBuyPricePerItem.Text, it.VendorStackSize)
	}
	return it, fmt.Sprintf("Item %d %s: %s %s/%s, item level %d, requires level %d, %d stat(s). Vendor: %s; buys it for %s.",
		it.ID, it.Name, it.Quality, it.Class, it.Subclass, it.ItemLevel, it.RequiredLevel, len(it.Stats), buy, it.VendorSellPrice.Text), nil
}

func (h *handlers) getRecipe(ctx context.Context, in recipeIn) (*wow.Recipe, string, error) {
	r, err := h.svc.Recipe(ctx, in.RecipeID)
	if err != nil {
		return nil, "", err
	}
	makes := "makes no item"
	if p := r.Product(); p != nil {
		qty := fmt.Sprintf("%g", r.CraftedQuantity.Min)
		if r.CraftedQuantity.Max > r.CraftedQuantity.Min {
			qty += fmt.Sprintf("-%g", r.CraftedQuantity.Max)
		}
		makes = fmt.Sprintf("makes %s x %s (%d)", qty, p.Name, p.ID)
	}
	parts := make([]string, 0, len(r.Reagents))
	for _, rg := range r.Reagents {
		parts = append(parts, fmt.Sprintf("%d x %s (%d)", rg.Quantity, rg.Name, rg.ID))
	}
	return r, fmt.Sprintf("Recipe %d %s %s from %s.", r.ID, r.Name, makes, orDash(strings.Join(parts, ", "))), nil
}

func (h *handlers) auctionPrices(ctx context.Context, in pricesIn) (*wow.Prices, string, error) {
	house, err := h.house(in.HouseID)
	if err != nil {
		return nil, "", err
	}
	p, err := h.svc.AuctionPrices(ctx, ruleset(in.RulesetID), house, in.ItemIDs)
	if err != nil {
		return nil, "", err
	}
	parts := make([]string, 0, len(p.Items))
	for _, it := range p.Items {
		if !it.Listed {
			parts = append(parts, fmt.Sprintf("%d: not listed", it.ItemID))
			continue
		}
		parts = append(parts, fmt.Sprintf("%d: cheapest %s, market %s, median %s, %d listed in %d auction(s)",
			it.ItemID, it.Cheapest.Text, it.Market.Text, it.Median.Text, it.Quantity, it.Auctions))
	}
	return p, fmt.Sprintf("House %d prices (unit prices; commodities snapshot %s, auctions snapshot %s): %s.",
		p.HouseID, orDash(p.CommoditiesSnapshot), orDash(p.AuctionsSnapshot), strings.Join(parts, "; ")), nil
}

func (h *handlers) character(ctx context.Context, in characterIn) (*wow.Character, string, error) {
	c, err := h.svc.Character(ctx, in.Character)
	if err != nil {
		return nil, "", err
	}
	guild := "no guild"
	if c.Guild != "" {
		guild = fmt.Sprintf("guild %q", c.Guild)
	}
	return c, fmt.Sprintf("%s %s (%s): level %d %s %s, %s, %s, last login %s.",
		c.Name, c.Surname, c.Character, c.Level, c.Race, c.Class, c.Faction, guild, orDash(c.LastLogin)), nil
}

func (h *handlers) professions(ctx context.Context, in characterIn) (*wow.Professions, string, error) {
	p, err := h.svc.Professions(ctx, in.Character)
	if err != nil {
		return nil, "", err
	}
	parts := make([]string, 0, len(p.Professions))
	for _, x := range p.Professions {
		parts = append(parts, fmt.Sprintf("%s %d/%d (%s, %d known recipes)", x.Name, x.SkillPoints, x.MaxSkillPoints, x.Kind, len(x.Recipes)))
	}
	return p, fmt.Sprintf("%s professions: %s.", p.Character, orDash(strings.Join(parts, "; "))), nil
}

func (h *handlers) equipment(ctx context.Context, in characterIn) (*wow.Equipment, string, error) {
	e, err := h.svc.Equipment(ctx, in.Character)
	if err != nil {
		return nil, "", err
	}
	parts := make([]string, 0, len(e.Items))
	for _, it := range e.Items {
		lvl := "?"
		if it.ItemLevel != nil {
			lvl = fmt.Sprint(*it.ItemLevel)
		}
		parts = append(parts, fmt.Sprintf("%s %s (ilvl %s, %s)", it.Slot, it.Name, lvl, it.Quality))
	}
	return e, fmt.Sprintf("%s has %d equipped item(s): %s.", e.Character, len(e.Items), strings.Join(parts, "; ")), nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
