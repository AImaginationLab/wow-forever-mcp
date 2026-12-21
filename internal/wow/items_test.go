package wow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

func newService(t *testing.T) (*Service, *blizzardtest.Server) {
	t.Helper()
	fake := blizzardtest.New(t)
	return New(fake.Client(t, 50, 1000), "us", nil), fake
}

func TestItem(t *testing.T) {
	s, fake := newService(t)
	it, err := s.Item(context.Background(), blizzardtest.ItemSword)
	if err != nil {
		t.Fatal(err)
	}
	if it.Name != "Sample Sword of Testing" || it.Quality != "EPIC" || it.ItemLevel != 60 ||
		it.RequiredLevel != 55 || it.Class != "Weapon" || it.Subclass != "Sword" || it.InventoryType != "WEAPONMAINHAND" {
		t.Errorf("basics: %+v", it)
	}
	if it.VendorSellPrice.Copper != 51234 || it.VendorSellPrice.Text != "5g 12s 34c" || it.VendorBuyPricePerItem.Copper != 0 {
		t.Errorf("vendor: %+v / %+v", it.VendorSellPrice, it.VendorBuyPricePerItem)
	}
	if len(it.Stats) != 2 || it.Stats[0].Type != "STAMINA" || it.Stats[0].Value != 12 {
		t.Errorf("stats: %+v", it.Stats)
	}
	if len(it.Effects) != 1 || !strings.Contains(it.Effects[0], "Fire") {
		t.Errorf("effects: %v", it.Effects)
	}
	if it.Weapon == nil || it.Weapon.MinDamage != 50 || it.Weapon.MaxDamage != 95 || it.Weapon.Speed != 2.6 {
		t.Errorf("weapon: %+v", it.Weapon)
	}
	if it.RequiredSkill == nil || it.RequiredSkill.Profession != "Blacksmithing" || it.RequiredSkill.Level != 225 {
		t.Errorf("skill: %+v", it.RequiredSkill)
	}
	if it.Binding != "ON_EQUIP" {
		t.Errorf("binding: %q", it.Binding)
	}
	// Untrusted text is cleaned: no newline, bidi override or bell survives.
	if strings.ContainsAny(it.Description, "\n‮\a") || !strings.HasPrefix(it.Description, "A fine test blade.") {
		t.Errorf("description not cleaned: %q", it.Description)
	}
	if it.Namespace != "static-forever-us" {
		t.Errorf("namespace: %q", it.Namespace)
	}
	// Cached: a second call makes no request.
	if _, err := s.Item(context.Background(), blizzardtest.ItemSword); err != nil {
		t.Fatal(err)
	}
	if n := fake.Hits("static-forever-us", "/data/wow/item/1002"); n != 1 {
		t.Errorf("hits = %d, want 1", n)
	}
}

func TestItemVendorPerItem(t *testing.T) {
	s, _ := newService(t)
	it, err := s.Item(context.Background(), blizzardtest.ItemCloth)
	if err != nil {
		t.Fatal(err)
	}
	// 400 copper buys a stack of 5: 80 copper each.
	if it.VendorBuyPricePerItem.Copper != 80 || it.VendorStackSize != 5 || it.VendorSellPrice.Copper != 10 {
		t.Errorf("vendor: per item %+v, stack %d, sell %+v", it.VendorBuyPricePerItem, it.VendorStackSize, it.VendorSellPrice)
	}
}

func TestItemNamespaceFallback(t *testing.T) {
	s, fake := newService(t)
	it, err := s.Item(context.Background(), blizzardtest.ItemFallback)
	if err != nil {
		t.Fatal(err)
	}
	if it.Name != "Fallback Flask" || it.Namespace != "static-classic1x-us" {
		t.Errorf("got %q from %q", it.Name, it.Namespace)
	}
	if fake.Hits("static-us", "/data/wow/item/1004") != 0 {
		t.Error("should stop at the first namespace that has it")
	}
}

func TestItemNotFoundEverywhere(t *testing.T) {
	s, fake := newService(t)
	_, err := s.Item(context.Background(), blizzardtest.ItemUnknown)
	if !errors.Is(err, blizzard.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
	if !strings.Contains(err.Error(), "9999") || !strings.Contains(err.Error(), "wow_search_items") {
		t.Errorf("error is not actionable: %v", err)
	}
	for _, ns := range []string{"static-forever-us", "static-classic1x-us", "static-us"} {
		if fake.Hits(ns, "/data/wow/item/9999") != 1 {
			t.Errorf("namespace %s not tried exactly once", ns)
		}
	}
}

func TestRecipe(t *testing.T) {
	s, _ := newService(t)
	r, err := s.Recipe(context.Background(), blizzardtest.RecipeTunic)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Testcloth Tunic" || r.CraftedItem == nil || r.CraftedItem.ID != 1003 ||
		r.CraftedQuantity.Min != 1 || r.CraftedQuantity.Max != 1 {
		t.Errorf("recipe: %+v", r)
	}
	if len(r.Reagents) != 2 || r.Reagents[0].ID != 1001 || r.Reagents[0].Quantity != 3 || r.Reagents[0].Name != "Testcloth Bolt" {
		t.Errorf("reagents: %+v", r.Reagents)
	}

	old, err := s.Recipe(context.Background(), blizzardtest.RecipeOld)
	if err != nil {
		t.Fatal(err)
	}
	if old.Namespace != "static-us" || old.CraftedItem != nil || old.AllianceCraftedItem == nil ||
		old.CraftedQuantity.Min != 2 || old.CraftedQuantity.Max != 4 || old.Reagents == nil {
		t.Errorf("fallback recipe: %+v", old)
	}
	if _, err := s.Recipe(context.Background(), 777); !errors.Is(err, blizzard.ErrNotFound) {
		t.Errorf("missing recipe: %v", err)
	}
}

func TestSearchItems(t *testing.T) {
	s, _ := newService(t)
	res, err := s.SearchItems(context.Background(), "testcloth", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 || res.Items[0].ID != 1001 || res.Items[0].Name != "Testcloth Bolt" ||
		res.Items[0].Quality != "COMMON" || res.Items[0].ItemLevel != 5 || res.Items[0].Class != "Trade Goods" {
		t.Errorf("results: %+v", res.Items)
	}
	one, err := s.SearchItems(context.Background(), "testcloth", 1)
	if err != nil || len(one.Items) != 1 {
		t.Errorf("limit 1: %+v, %v", one, err)
	}
	none, err := s.SearchItems(context.Background(), "zzzz", 10)
	if err != nil || len(none.Items) != 0 || none.Items == nil {
		t.Errorf("no match: %+v, %v", none, err)
	}
}

func TestAuctionHouses(t *testing.T) {
	s, _ := newService(t)
	hs, err := s.AuctionHouses(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(hs.Houses) != 4 {
		t.Fatalf("houses: %+v", hs.Houses)
	}
	want := map[int64][2]string{
		110: {"alliance", "PvP"}, 114: {"horde", "Normal"}, 116: {"blackwater", "PvP"}, 112: {"alliance", "reserved (empty)"},
	}
	for _, h := range hs.Houses {
		if w := want[h.ID]; h.Faction != w[0] || h.UnofficialRealmType != w[1] {
			t.Errorf("house %d: faction %q realm %q, want %v", h.ID, h.Faction, h.UnofficialRealmType, w)
		}
	}
	if hs.Houses[0].ID != 110 || hs.Houses[1].ID != 112 {
		t.Errorf("houses should be sorted by id: %+v", hs.Houses)
	}
	if !strings.Contains(strings.ToLower(hs.Note), "unofficial") {
		t.Errorf("note must say the mapping is unofficial: %q", hs.Note)
	}
	if _, err := s.AuctionHouses(context.Background(), 99); !errors.Is(err, blizzard.ErrNotFound) {
		t.Errorf("unknown ruleset: %v", err)
	}
}

func TestSearchRanksExactMatchFirst(t *testing.T) {
	s, fake := newService(t)
	var pageSize string
	fake.Handle("/data/wow/search/item", func(w http.ResponseWriter, r *http.Request) {
		pageSize = r.URL.Query().Get("_pageSize")
		_, _ = w.Write([]byte(blizzardtest.DyeSearch))
	})
	res, err := s.SearchItems(context.Background(), "Test  DYE", 3)
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, it := range res.Items {
		ids = append(ids, it.ID)
	}
	// exact (1104), prefix (1102), all words (1103); "Dyed Testing Robe" is cut.
	if fmt.Sprint(ids) != "[1104 1102 1103]" {
		t.Errorf("ranking = %v, want [1104 1102 1103]", ids)
	}
	if pageSize != "100" {
		t.Errorf("_pageSize = %q, want 100 (rank locally, then apply limit)", pageSize)
	}
}

func TestSearchRank(t *testing.T) {
	cases := []struct {
		name string
		want int
	}{
		{"Red Dye", rankExact}, {"red dye", rankExact}, {"Red Dye Bandana", rankPrefix},
		{"Small Red Dye Pouch", rankAllWords}, {"Dye, Red", rankAllWords}, {"Red Burlap Bandana", rankOther},
		{"Reddish Dyed Cloth", rankOther},
	}
	for _, c := range cases {
		if got := searchRank("red dye", c.name); got != c.want {
			t.Errorf("searchRank(%q) = %d, want %d", c.name, got, c.want)
		}
	}
}
