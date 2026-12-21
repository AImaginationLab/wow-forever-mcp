package server

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

var updateUIFixtures = flag.Bool("update-ui-fixtures", false, "rewrite ui/test/fixtures from the fake Blizzard API")

// uiFixturesToday is the date passed to the tools that take one.
const uiFixturesToday = "2026-12-21"

// uiFixtureCalls is one call per panel tool, in order. The fake Blizzard API
// only has made-up names, so the fixtures are safe to commit.
var uiFixtureCalls = []struct {
	tool string
	args map[string]any
}{
	{"wow_find_deals", map[string]any{"house_id": blizzardtest.House, "min_profit_copper": 0}},
	{"wow_vendor_flips", map[string]any{"house_id": blizzardtest.House}},
	{"wow_character_crafts", map[string]any{"character": blizzardtest.Character, "house_id": blizzardtest.House}},
	{"wow_profession_materials", map[string]any{"character": blizzardtest.Character, "house_id": blizzardtest.House}},
	{"wow_market_depth", nil}, // filled from the first deal: its item and units
	{"wow_get_character", map[string]any{"character": blizzardtest.Character}},
	{"wow_get_character_equipment", map[string]any{"character": blizzardtest.Character}},
	{"wow_get_character_professions", map[string]any{"character": blizzardtest.Character}},
	{"wow_find_auction_house", map[string]any{"character": blizzardtest.Character}},
	{"wow_holidays", map[string]any{"today": uiFixturesToday, "house_id": blizzardtest.House}},
	{"wow_darkmoon_faire", map[string]any{"today": uiFixturesToday, "house_id": blizzardtest.House}},
}

// TestWriteUIFixtures writes each panel tool's structuredContent to
// ui/test/fixtures/<tool>.json. It runs only with -update-ui-fixtures:
//
//	go test ./internal/server -run TestWriteUIFixtures -update-ui-fixtures
func TestWriteUIFixtures(t *testing.T) {
	if !*updateUIFixtures {
		t.Skip("run with -update-ui-fixtures to rewrite ui/test/fixtures")
	}
	cs, _ := connect(t, 0)
	dir := filepath.Join("..", "..", "ui", "test", "fixtures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var deals wow.Deals
	for _, c := range uiFixtureCalls {
		args := c.args
		if c.tool == "wow_market_depth" {
			if len(deals.Deals) == 0 {
				t.Fatal("wow_market_depth needs a deal from wow_find_deals first")
			}
			d := deals.Deals[0]
			args = map[string]any{"item_id": d.ItemID, "house_id": blizzardtest.House, "quantity": d.Units}
		}
		res := call(t, cs, c.tool, args)
		if res.IsError || res.StructuredContent == nil {
			t.Fatalf("%s: %s", c.tool, text(res))
		}
		if c.tool == "wow_find_deals" {
			structured(t, res, &deals)
		}
		b, err := json.MarshalIndent(res.StructuredContent, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.tool+".json"), append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
