package wow

import (
	"context"
	"strings"
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

const house = blizzardtest.House

func TestPriceRecipe(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	p, err := s.PriceRecipe(ctx, 1, house, blizzardtest.RecipeTunic, 1)
	if err != nil {
		t.Fatal(err)
	}
	// 3 cloth at 100 + 1 dust at 2 = 302; 1 helm at market 10000 = 9500 after the cut.
	if len(p.Reagents) != 2 || p.Reagents[0].Total.Copper != 300 || p.Reagents[0].UnitCost.Copper != 100 ||
		p.Reagents[1].Total.Copper != 2 || p.Reagents[0].ShortBy != 0 {
		t.Errorf("reagents: %+v", p.Reagents)
	}
	if p.Cost == nil || p.Cost.Copper != 302 || p.RevenueAfterCut == nil || p.RevenueAfterCut.Copper != 9500 ||
		p.Profit == nil || p.Profit.Copper != 9198 || p.MarginPct == nil || *p.MarginPct != 3045.7 {
		t.Errorf("totals: cost %v revenue %v profit %v margin %v", p.Cost, p.RevenueAfterCut, p.Profit, p.MarginPct)
	}
	if p.Product == nil || p.Product.ItemID != 1003 || p.Product.Quantity != 1 || p.Product.Listed != 2 ||
		p.Product.MarketUnit.Copper != 10000 {
		t.Errorf("product: %+v", p.Product)
	}

	two, err := s.PriceRecipe(ctx, 1, house, blizzardtest.RecipeTunic, 2)
	if err != nil {
		t.Fatal(err)
	}
	// 6 cloth = 600; 2 dust = 2 + 7 = 9; revenue 2 x 10000 -> 19000.
	if two.Cost.Copper != 609 || two.RevenueAfterCut.Copper != 19000 || two.Profit.Copper != 18391 {
		t.Errorf("crafts=2: cost %v revenue %v profit %v", two.Cost, two.RevenueAfterCut, two.Profit)
	}
}

func TestPriceRecipeUnknownReagent(t *testing.T) {
	s, _ := newService(t)
	p, err := s.PriceRecipe(context.Background(), 1, house, blizzardtest.RecipeBrew, 1)
	if err != nil {
		t.Fatal(err)
	}
	var unknown *ReagentCost
	for i := range p.Reagents {
		if p.Reagents[i].ItemID == blizzardtest.ItemUnlisted {
			unknown = &p.Reagents[i]
		}
	}
	if unknown == nil || unknown.Status != "unknown" || unknown.Total != nil || unknown.UnitCost != nil ||
		!strings.Contains(unknown.Note, "Not on the auction house: bought from a vendor or gathered") {
		t.Fatalf("unknown reagent: %+v", unknown)
	}
	if p.Profit != nil || p.Cost != nil || p.MarginPct != nil || len(p.Reasons) == 0 {
		t.Errorf("profit must be null with a reason, never guessed: %+v", p)
	}
	if p.RevenueAfterCut == nil || p.RevenueAfterCut.Copper != 47500 {
		t.Errorf("revenue is still known: %v", p.RevenueAfterCut)
	}
}

func TestPriceRecipeNoReagentsNoMargin(t *testing.T) {
	s, _ := newService(t)
	p, err := s.PriceRecipe(context.Background(), 1, house, blizzardtest.RecipeOld, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Makes 2 dust at market 7 = 14 -> 13 after the cut; costs nothing.
	if p.Product.Quantity != 2 || p.Profit == nil || p.Profit.Copper != 13 || p.MarginPct != nil {
		t.Errorf("recipe 502: product %+v profit %v margin %v", p.Product, p.Profit, p.MarginPct)
	}
}

func TestPriceRecipeValidation(t *testing.T) {
	s, _ := newService(t)
	for _, crafts := range []int64{0, 201} {
		if _, err := s.PriceRecipe(context.Background(), 1, house, 501, crafts); err == nil || !strings.Contains(err.Error(), "crafts") {
			t.Errorf("crafts=%d: %v", crafts, err)
		}
	}
}

func TestCharacterCrafts(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	c, err := s.CharacterCrafts(ctx, blizzardtest.Character, 1, house, 15, 100)
	if err != nil {
		t.Fatal(err)
	}
	if c.RecipesConsidered != 3 || c.RecipesSkipped != 0 || len(c.Crafts) != 3 {
		t.Fatalf("crafts: %+v", c)
	}
	if c.Crafts[0].RecipeID != 501 || c.Crafts[0].Profit.Copper != 9198 || c.Crafts[0].ProductListed != 2 ||
		c.Crafts[1].RecipeID != 502 || c.Crafts[2].RecipeID != 503 || c.Crafts[2].Profit != nil || c.Crafts[2].Reason == "" {
		t.Errorf("ranking (profit, nulls last): %+v", c.Crafts)
	}
	// Recipe 503 needs 1 helm, listed only as one auction of 2.
	if !strings.Contains(c.Crafts[2].Note, "whole") || c.Crafts[0].Note != "" {
		t.Errorf("overshoot note: %q / %q", c.Crafts[2].Note, c.Crafts[0].Note)
	}
	capped, err := s.CharacterCrafts(ctx, blizzardtest.Character, 1, house, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if capped.RecipesConsidered != 2 || capped.RecipesSkipped != 1 || len(capped.Crafts) != 1 {
		t.Errorf("capped: %+v", capped)
	}
	if _, err := s.CharacterCrafts(ctx, blizzardtest.Character, 1, house, 51, 100); err == nil {
		t.Error("limit 51 accepted")
	}
}

func TestProfessionMaterials(t *testing.T) {
	s, _ := newService(t)
	m, err := s.ProfessionMaterials(context.Background(), blizzardtest.Character, 1, house, 100, 40)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Materials) != 4 {
		t.Fatalf("materials: %+v", m.Materials)
	}
	dust, cloth, helm, unob := m.Materials[0], m.Materials[1], m.Materials[2], m.Materials[3]
	if helm.ItemID != blizzardtest.ItemHelm || helm.UsedBy != 1 {
		t.Errorf("helm: %+v", helm)
	}
	if dust.ItemID != 1005 || !dust.Deal || dust.DealUnits != 1 || dust.Cheapest.Copper != 2 || dust.Market.Copper != 7 {
		t.Errorf("dust (a deal, first): %+v", dust)
	}
	if cloth.ItemID != 1001 || cloth.Deal || cloth.UsedBy != 2 || len(cloth.Recipes) != 2 || cloth.Listed != 18 {
		t.Errorf("cloth: %+v", cloth)
	}
	if unob.ItemID != blizzardtest.ItemUnlisted || unob.Cheapest != nil || unob.Market != nil || unob.Listed != 0 || unob.Deal {
		t.Errorf("unlisted reagent: %+v", unob)
	}
	if m.RecipesConsidered != 3 || m.RecipesSkipped != 0 {
		t.Errorf("counts: %+v", m)
	}
}
