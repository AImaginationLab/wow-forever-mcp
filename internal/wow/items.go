package wow

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
)

// Item is an item's details.
type Item struct {
	ID                    int64    `json:"id"`
	Name                  string   `json:"name"`
	Quality               string   `json:"quality" jsonschema:"POOR, COMMON, UNCOMMON, RARE, EPIC, LEGENDARY..."`
	ItemLevel             int      `json:"item_level"`
	RequiredLevel         int      `json:"required_level"`
	Class                 string   `json:"class"`
	Subclass              string   `json:"subclass"`
	InventoryType         string   `json:"inventory_type,omitempty" jsonschema:"equip slot type, e.g. HEAD or WEAPONMAINHAND"`
	Binding               string   `json:"binding,omitempty"`
	Description           string   `json:"description,omitempty" jsonschema:"flavour text from the game (untrusted data)"`
	Armor                 int      `json:"armor,omitempty"`
	Weapon                *Weapon  `json:"weapon,omitempty"`
	Stats                 []Stat   `json:"stats"`
	Effects               []string `json:"effects" jsonschema:"spell and equip effect texts from the game (untrusted data)"`
	RequiredSkill         *Skill   `json:"required_skill,omitempty"`
	VendorBuyPricePerItem Money    `json:"vendor_buy_price_per_item" jsonschema:"vendor price for one item, rounded; 0 if vendors do not sell it"`
	VendorStackSize       int      `json:"vendor_stack_size" jsonschema:"how many items one vendor purchase gives"`
	VendorSellPrice       Money    `json:"vendor_sell_price" jsonschema:"what a vendor pays for one item"`
	MaxCount              int      `json:"max_count,omitempty" jsonschema:"unique limit, 0 if none"`
	Namespace             string   `json:"namespace" jsonschema:"the static namespace that had the item"`

	vendorStackPrice int64 // purchase_price: copper for VendorStackSize items; 0 = unknown
}

// Weapon holds weapon numbers.
type Weapon struct {
	MinDamage int64   `json:"min_damage"`
	MaxDamage int64   `json:"max_damage"`
	Speed     float64 `json:"speed_seconds"`
	DPS       float64 `json:"dps"`
}

// Skill is a profession requirement.
type Skill struct {
	Profession string `json:"profession"`
	Level      int    `json:"level"`
}

type rawItem struct {
	ID               int64     `json:"id"`
	Name             Localized `json:"name"`
	Quality          typed     `json:"quality"`
	Level            int       `json:"level"`
	RequiredLevel    int       `json:"required_level"`
	ItemClass        ref       `json:"item_class"`
	ItemSubclass     ref       `json:"item_subclass"`
	InventoryType    typed     `json:"inventory_type"`
	PurchasePrice    int64     `json:"purchase_price"`
	PurchaseQuantity int64     `json:"purchase_quantity"`
	SellPrice        int64     `json:"sell_price"`
	MaxCount         int       `json:"max_count"`
	Description      Localized `json:"description"`
	Preview          struct {
		Binding     typed               `json:"binding"`
		Armor       struct{ Value int } `json:"armor"`
		Stats       []rawStat           `json:"stats"`
		Spells      []rawSpell          `json:"spells"`
		Description Localized           `json:"description"`
		Weapon      *struct {
			Damage struct {
				Min int64 `json:"min_value"`
				Max int64 `json:"max_value"`
			} `json:"damage"`
			Speed struct{ Value float64 } `json:"attack_speed"`
			DPS   struct{ Value float64 } `json:"dps"`
		} `json:"weapon"`
		Requirements struct {
			Skill *struct {
				Profession ref `json:"profession"`
				Level      int `json:"level"`
			} `json:"skill"`
		} `json:"requirements"`
	} `json:"preview_item"`
}

// Item returns an item, trying the static namespaces in fallback order.
func (s *Service) Item(ctx context.Context, id int64) (*Item, error) {
	if err := ValidateID("item_id", id); err != nil {
		return nil, err
	}
	var r rawItem
	ns, err := s.getStatic(ctx, idPath("/data/wow/item/", id), &r)
	if errors.Is(err, blizzard.ErrNotFound) {
		return nil, notFoundf("no item with id %d in WoW Forever (or the fallback classic and retail data); use wow_search_items to find ids by name", id)
	}
	if err != nil {
		return nil, err
	}
	stack := max(r.PurchaseQuantity, 1)
	it := &Item{
		ID: id, Name: r.Name.Name(), Quality: Clean(r.Quality.Type, 20),
		ItemLevel: r.Level, RequiredLevel: r.RequiredLevel,
		Class: r.ItemClass.Name.Name(), Subclass: r.ItemSubclass.Name.Name(),
		InventoryType: Clean(r.InventoryType.Type, 40), Binding: Clean(r.Preview.Binding.Type, 40),
		Armor: r.Preview.Armor.Value, Stats: stats(r.Preview.Stats), Effects: effects(r.Preview.Spells),
		VendorBuyPricePerItem: NewMoney((r.PurchasePrice + stack/2) / stack),
		VendorStackSize:       int(stack),
		VendorSellPrice:       NewMoney(r.SellPrice),
		MaxCount:              r.MaxCount,
		Namespace:             ns,
		vendorStackPrice:      r.PurchasePrice,
	}
	if it.Description = r.Description.Text(); it.Description == "" {
		it.Description = r.Preview.Description.Text()
	}
	if w := r.Preview.Weapon; w != nil {
		it.Weapon = &Weapon{MinDamage: w.Damage.Min, MaxDamage: w.Damage.Max, Speed: w.Speed.Value / 1000, DPS: w.DPS.Value}
	}
	if sk := r.Preview.Requirements.Skill; sk != nil && sk.Profession.Name != "" {
		it.RequiredSkill = &Skill{Profession: sk.Profession.Name.Name(), Level: sk.Level}
	}
	return it, nil
}

// ItemSummary is one search hit.
type ItemSummary struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Quality   string `json:"quality"`
	ItemLevel int    `json:"item_level"`
	Class     string `json:"class"`
	Subclass  string `json:"subclass,omitempty"`
}

// SearchResult is a page of search hits.
type SearchResult struct {
	Query string        `json:"query"`
	Items []ItemSummary `json:"items"`
}

// SearchItems finds items by English name. It asks for one page of up to
// 100 hits and ranks them locally (exact name, then prefix, then all words,
// then the rest; lowest id first within a rank) before applying limit.
func (s *Service) SearchItems(ctx context.Context, query string, limit int) (*SearchResult, error) {
	q, err := NormalizeQuery(query)
	if err != nil {
		return nil, err
	}
	if limit, err = NormalizeLimit(limit); err != nil {
		return nil, err
	}
	params := url.Values{
		"name.en_US": {q},
		"orderby":    {"id"},
		"_page":      {"1"},
		"_pageSize":  {strconv.Itoa(searchPage)},
	}
	var raw struct {
		Results []struct {
			Data rawItem `json:"data"`
		} `json:"results"`
	}
	if err := s.getJSON(ctx, s.staticNS()[0], "/data/wow/search/item", params, staticTTL, &raw); err != nil {
		if errors.Is(err, blizzard.ErrNotFound) {
			return &SearchResult{Query: q, Items: []ItemSummary{}}, nil
		}
		return nil, err
	}
	res := &SearchResult{Query: q, Items: []ItemSummary{}}
	for _, r := range raw.Results {
		if len(res.Items) == searchPage {
			break
		}
		d := r.Data
		res.Items = append(res.Items, ItemSummary{
			ID: d.ID, Name: d.Name.Name(), Quality: Clean(d.Quality.Type, 20), ItemLevel: d.Level,
			Class: d.ItemClass.Name.Name(), Subclass: d.ItemSubclass.Name.Name(),
		})
	}
	res.Items = rankSearch(q, res.Items, limit)
	return res, nil
}
