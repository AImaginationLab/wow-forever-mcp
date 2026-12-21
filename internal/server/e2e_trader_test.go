package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

var phase2Tools = []string{
	"wow_price_recipe", "wow_character_crafts", "wow_market_depth", "wow_find_deals",
	"wow_vendor_flips", "wow_darkmoon_faire", "wow_profession_materials",
}

func TestCallTraderTools(t *testing.T) {
	cs, _ := connect(t, blizzardtest.House)
	c := blizzardtest.Character

	res := call(t, cs, "wow_price_recipe", map[string]any{"recipe_id": 501})
	wantOK(t, "price recipe", res, "profit 91s 98c")
	res = call(t, cs, "wow_price_recipe", map[string]any{"recipe_id": 503, "crafts": 2})
	wantOK(t, "price recipe unknown", res, "Profit is unknown")
	var rp wow.RecipePrice
	structured(t, res, &rp)
	if rp.Profit != nil || rp.Crafts != 2 {
		t.Errorf("recipe 503: %+v", rp)
	}

	res = call(t, cs, "wow_character_crafts", map[string]any{"character": c})
	wantOK(t, "crafts", res, "Testcloth Tunic 91s 98c (2 listed)")

	res = call(t, cs, "wow_market_depth", map[string]any{"item_id": 1001, "quantity": 15})
	wantOK(t, "depth", res, "Buying 15 costs 15s 60c")
	var d wow.Depth
	structured(t, res, &d)
	if len(d.Tiers) != 3 || d.SuggestedListPrice.Unit.Copper != 99 {
		t.Errorf("depth: %+v", d)
	}

	// Defaults from the schema: min_profit_copper 10000 keeps only the ore.
	res = call(t, cs, "wow_find_deals", nil)
	wantOK(t, "deals", res, "check in game before buying")
	var deals wow.Deals
	structured(t, res, &deals)
	if len(deals.Deals) != 1 || deals.Deals[0].Name != "Bargain Ore" {
		t.Errorf("deals: %+v", deals.Deals)
	}
	res = call(t, cs, "wow_find_deals", map[string]any{"min_profit_copper": 0})
	structured(t, res, &deals)
	if len(deals.Deals) != 2 {
		t.Errorf("explicit min_profit_copper 0 must be kept: %+v", deals.Deals)
	}

	res = call(t, cs, "wow_vendor_flips", map[string]any{"limit": 5})
	wantOK(t, "flips", res, "vendor flip(s) on house 116")

	res = call(t, cs, "wow_darkmoon_faire", map[string]any{"today": "2026-12-20"})
	wantOK(t, "faire", res, "estimated (community schedule)")
	var f wow.Faire
	structured(t, res, &f)
	if f.Schedule.Opens != "2027-01-04" || len(f.Decks) != 4 || len(f.TurnIns) == 0 {
		t.Errorf("faire: %+v", f.Schedule)
	}

	res = call(t, cs, "wow_profession_materials", map[string]any{"character": c})
	wantOK(t, "materials", res, "1 deal(s)")
}

func TestTraderErrorPaths(t *testing.T) {
	cs, _ := connect(t, 0)
	c := blizzardtest.Character
	wantToolError(t, "no house", call(t, cs, "wow_find_deals", nil), "run the wow-choose-house skill")
	wantToolError(t, "crafts 0", call(t, cs, "wow_price_recipe", map[string]any{"recipe_id": 501, "house_id": 116, "crafts": 0}), "crafts")
	wantToolError(t, "crafts 201", call(t, cs, "wow_price_recipe", map[string]any{"recipe_id": 501, "house_id": 116, "crafts": 201}), "crafts")
	wantToolError(t, "bad character", call(t, cs, "wow_character_crafts", map[string]any{"character": "x", "house_id": 116}), "character")
	wantToolError(t, "big quantity", call(t, cs, "wow_market_depth", map[string]any{"item_id": 1001, "house_id": 116, "quantity": 100001}), "quantity")
	wantToolError(t, "bad ratio", call(t, cs, "wow_find_deals", map[string]any{"house_id": 116, "max_ratio": 0.99}), "max_ratio")
	wantToolError(t, "bad date", call(t, cs, "wow_darkmoon_faire", map[string]any{"house_id": 116, "today": "2026-13-40"}), "YYYY-MM-DD")
	wantToolError(t, "bad limit", call(t, cs, "wow_vendor_flips", map[string]any{"house_id": 116, "limit": 0}), "limit")
	wantToolError(t, "unknown character", call(t, cs, "wow_profession_materials", map[string]any{"character": "nobody-atall", "house_id": 116}), "not found")
	wantToolError(t, "max recipes", call(t, cs, "wow_profession_materials", map[string]any{"character": c, "house_id": 116, "max_recipes": 500}), "max_recipes")
}

func TestPrompts(t *testing.T) {
	cs, _ := connect(t, 0)
	ctx := context.Background()
	list, err := cs.ListPrompts(ctx, &mcp.ListPromptsParams{})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, p := range list.Prompts {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "wow-choose-house,wow-crafting-advisor,wow-deal-hunter,wow-faire-prep,wow-material-shopper" {
		t.Errorf("prompts: %v", names)
	}
	got, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-crafting-advisor",
		Arguments: map[string]string{"character": "Testy-Mctestface", "house_id": "116"}})
	if err != nil {
		t.Fatal(err)
	}
	text := got.Messages[0].Content.(*mcp.TextContent).Text
	for _, want := range []string{"character: testy-mctestface", "house_id: 116", "wow_character_crafts", "wow_market_depth"} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt text lacks %q", want)
		}
	}
	bare, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-choose-house"})
	if err != nil {
		t.Fatal(err)
	}
	if bt := bare.Messages[0].Content.(*mcp.TextContent).Text; !strings.HasPrefix(bt, "Follow these instructions.\n\n# ") || strings.Contains(bt, "with .") {
		t.Errorf("wow-choose-house without arguments: %q", bt[:min(len(bt), 80)])
	}
	withChar, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-choose-house", Arguments: map[string]string{"character": "Testy-Mctestface"}})
	if err != nil {
		t.Fatal(err)
	}
	if ct := withChar.Messages[0].Content.(*mcp.TextContent).Text; !strings.Contains(ct, "Follow these instructions with character: testy-mctestface.") {
		t.Errorf("wow-choose-house with a character: %q", ct[:min(len(ct), 80)])
	}
	if _, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-choose-house", Arguments: map[string]string{"character": "no"}}); err == nil {
		t.Error("bad optional character accepted")
	}
	noHouse, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-deal-hunter"})
	if err != nil {
		t.Fatal(err)
	}
	if nt := noHouse.Messages[0].Content.(*mcp.TextContent).Text; !strings.Contains(nt, "house_id: unknown (run wow-choose-house first, or call wow_find_auction_house with the player's character)") {
		t.Errorf("wow-deal-hunter without a house: %q", nt[:min(len(nt), 160)])
	}
	if _, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-deal-hunter", Arguments: map[string]string{"house_id": "abc"}}); err == nil || !strings.Contains(err.Error(), "wow-choose-house") {
		t.Errorf("bad house_id: %v", err)
	}
	if _, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "wow-material-shopper", Arguments: map[string]string{"character": "no"}}); err == nil {
		t.Error("bad character accepted")
	}
}

func TestFindAuctionHouseTool(t *testing.T) {
	cs, _ := connect(t, 0)
	res := call(t, cs, "wow_find_auction_house", map[string]any{"character": blizzardtest.Character})
	wantOK(t, "find house", res, "Testy-Mctestface (Alliance, PvP): Alliance Auction House 110 (best guess from the community mapping). Neutral: Blackwater Auction House 116.")
	var m wow.HouseMatch
	structured(t, res, &m)
	if m.House == nil || m.House.ID != 110 || m.KeepIt == "" {
		t.Errorf("match: %+v", m)
	}
	res = call(t, cs, "wow_find_auction_house", map[string]any{"character": "nomatch-tester"})
	wantOK(t, "find house, no match", res, "Nomatch-Tester (Horde, Hardcore): no auction house is mapped to this ruleset; candidates: 114 Horde Auction House")
	wantToolError(t, "bad character", call(t, cs, "wow_find_auction_house", map[string]any{"character": "x"}), "character")
}

func TestHouseCompletion(t *testing.T) {
	cs, _ := connect(t, 0)
	ctx := context.Background()
	complete := func(arg, value string) []string {
		res, err := cs.Complete(ctx, &mcp.CompleteParams{
			Ref:      &mcp.CompleteReference{Type: "ref/prompt", Name: "wow-deal-hunter"},
			Argument: mcp.CompleteParamsArgument{Name: arg, Value: value},
		})
		if err != nil {
			t.Fatalf("complete: %v", err)
		}
		return res.Completion.Values
	}
	if got := strings.Join(complete("house_id", "11"), ","); got != "110,112,114,116" {
		t.Errorf("house_id 11 -> %s", got)
	}
	if got := complete("house_id", "116"); len(got) != 1 {
		t.Errorf("house_id 116 -> %v", got)
	}
	if got := complete("character", "te"); len(got) != 0 {
		t.Errorf("character must not complete: %v", got)
	}
}

func TestSkillsExtension(t *testing.T) {
	cs, _ := connect(t, 0)
	ctx := context.Background()
	disc, err := cs.Discover(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if disc.Capabilities == nil || disc.Capabilities.Resources == nil || disc.Capabilities.Extensions[SkillsExtension] == nil ||
		disc.Capabilities.Prompts == nil || disc.Capabilities.Completions == nil || disc.Capabilities.Logging != nil {
		t.Fatalf("capabilities: %+v", disc.Capabilities)
	}
	list, err := mcp.CallCustomMethod[*skillsListParams, *skillsListResult](ctx, cs, "skills/list", &skillsListParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Skills) != 5 || list.ResultType != "complete" || list.TTLMs <= 0 || list.CacheScope != "public" {
		t.Fatalf("skills/list: %+v", list)
	}
	for _, e := range list.Skills {
		name := e.Frontmatter["name"]
		if e.URI != "skill://"+name+"/SKILL.md" || len(e.Resources) != 1 || e.Frontmatter["description"] == "" {
			t.Errorf("entry: %+v", e)
		}
		rr, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: e.URI})
		if err != nil {
			t.Fatal(err)
		}
		body := rr.Contents[0].Text
		sum := sha256.Sum256([]byte(body))
		if e.Resources[0].Digest != "sha256:"+hex.EncodeToString(sum[:]) || e.Resources[0].Size != len(body) || rr.Contents[0].MIMEType != "text/markdown" {
			t.Errorf("%s: manifest does not match the served bytes", name)
		}
	}
	got, err := mcp.CallCustomMethod[*skillsGetParams, *skillsGetResult](ctx, cs, "skills/get", &skillsGetParams{URI: "skill://wow-faire-prep/SKILL.md"})
	if err != nil || got.Skill.Frontmatter["name"] != "wow-faire-prep" {
		t.Errorf("skills/get: %+v, %v", got, err)
	}
	if _, err := mcp.CallCustomMethod[*skillsGetParams, *skillsGetResult](ctx, cs, "skills/get", &skillsGetParams{URI: "skill://nope/SKILL.md"}); err == nil || !strings.Contains(err.Error(), "unknown skill") {
		t.Errorf("unknown skill: %v", err)
	}
}

// TestLegacyInitializeClient covers clients that still open with the
// 2025-11-25 initialize handshake.
func TestLegacyInitializeClient(t *testing.T) {
	fake := blizzardtest.New(t)
	srv := New(Options{Service: wow.New(fake.Client(t, 50, 5000), "us", nil), DefaultHouse: blizzardtest.House})
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "legacy", Version: "test"}, nil)
	must(mcp.AddSendingCustomMethod[*skillsListParams, *skillsListResult](client, "skills/list"))
	cs, err := client.Connect(ctx, ct, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close(); _ = ss.Wait() }()
	init := cs.InitializeResult()
	if init == nil || init.ProtocolVersion != "2025-11-25" || init.Capabilities.Tools == nil ||
		init.Capabilities.Extensions[SkillsExtension] == nil || init.Capabilities.Logging != nil {
		t.Fatalf("initialize: %+v", init)
	}
	tools, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil || len(tools.Tools) != len(allTools) {
		t.Fatalf("tools: %v", err)
	}
	wantOK(t, "legacy prices", call(t, cs, "wow_get_auction_prices", map[string]any{"item_ids": []int{1001}}), "House 116")
	list, err := mcp.CallCustomMethod[*skillsListParams, *skillsListResult](ctx, cs, "skills/list", &skillsListParams{})
	if err != nil || len(list.Skills) != 5 {
		t.Errorf("skills/list on a legacy session: %v", err)
	}
}

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/summaries.golden")

// goldenCalls is one call per tool; the summaries must not change when
// fields are added to the structured results.
var goldenCalls = map[string]map[string]any{
	"wow_list_auction_houses":       nil,
	"wow_search_items":              {"query": "testcloth", "limit": 5},
	"wow_get_item":                  {"item_id": 1001},
	"wow_get_recipe":                {"recipe_id": 501},
	"wow_get_auction_prices":        {"item_ids": []int{1001, 1002, 4242}},
	"wow_get_character":             {"character": blizzardtest.Character},
	"wow_get_character_professions": {"character": blizzardtest.Character},
	"wow_get_character_equipment":   {"character": blizzardtest.Character},
	"wow_find_auction_house":        {"character": blizzardtest.Character},
	"wow_price_recipe":              {"recipe_id": 501},
	"wow_character_crafts":          {"character": blizzardtest.Character},
	"wow_market_depth":              {"item_id": 1001, "quantity": 15},
	"wow_find_deals":                {"min_profit_copper": 0},
	"wow_vendor_flips":              {"limit": 5},
	"wow_darkmoon_faire":            {"today": "2026-12-20"},
	"wow_profession_materials":      {"character": blizzardtest.Character},
	"wow_holidays":                  {"today": "2026-12-21"},
}

func TestSummariesUnchanged(t *testing.T) {
	cs, _ := connect(t, blizzardtest.House)
	var b strings.Builder
	for _, name := range allTools {
		args, ok := goldenCalls[name]
		if !ok {
			t.Fatalf("no golden call for tool %s", name)
		}
		res := call(t, cs, name, args)
		if res.IsError || len(res.Content) == 0 {
			t.Fatalf("%s: %s", name, text(res))
		}
		tc, ok := res.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("%s: first content is not text", name)
		}
		b.WriteString(name + "\t" + strings.ReplaceAll(tc.Text, "\n", "\\n") + "\n")
	}
	const path = "testdata/summaries.golden"
	if *updateGolden {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != b.String() {
		t.Errorf("summaries changed.\nwant:\n%s\ngot:\n%s", want, b.String())
	}
}

// panelFieldsRequests is the fake server's request count after the calls in
// TestPanelFields. It was measured before the panel fields existed: the
// fields add no Blizzard requests.
const panelFieldsRequests = 174

func TestPanelFields(t *testing.T) {
	cs, fake := connect(t, blizzardtest.House)
	c := blizzardtest.Character
	const label = "Blackwater · PvP"

	var deals wow.Deals
	structured(t, call(t, cs, "wow_find_deals", map[string]any{"min_profit_copper": 0}), &deals)
	var flips wow.VendorFlips
	structured(t, call(t, cs, "wow_vendor_flips", map[string]any{"limit": 5}), &flips)
	var crafts wow.Crafts
	structured(t, call(t, cs, "wow_character_crafts", map[string]any{"character": c}), &crafts)
	var mats wow.Materials
	structured(t, call(t, cs, "wow_profession_materials", map[string]any{"character": c}), &mats)
	var depth wow.Depth
	structured(t, call(t, cs, "wow_market_depth", map[string]any{"item_id": 1001}), &depth)
	var faire wow.Faire
	structured(t, call(t, cs, "wow_darkmoon_faire", map[string]any{"today": "2026-12-20"}), &faire)
	t.Logf("requests: %d", fake.Total())

	for name, got := range map[string]string{
		"deals": deals.HouseLabel, "flips": flips.HouseLabel, "crafts": crafts.HouseLabel,
		"materials": mats.HouseLabel, "depth": depth.HouseLabel, "faire": faire.HouseLabel,
	} {
		if got != label {
			t.Errorf("%s house_label = %q, want %q", name, got, label)
		}
	}
	for name, got := range map[string]string{
		"deals": deals.SnapshotTime, "flips": flips.SnapshotTime, "crafts": crafts.SnapshotTime, "materials": mats.SnapshotTime,
	} {
		if got == "" {
			t.Errorf("%s snapshot_time is empty", name)
		}
	}
	if len(deals.Deals) == 0 {
		t.Fatal("no deals")
	}
	wantQuality := map[int64]string{1006: "COMMON", 1005: "UNCOMMON"}
	for _, d := range deals.Deals {
		if d.Listed < d.Units {
			t.Errorf("deal %d: listed_quantity %d < units %d", d.ItemID, d.Listed, d.Units)
		}
		if d.Quality != wantQuality[d.ItemID] {
			t.Errorf("deal %d: quality %q, want %q", d.ItemID, d.Quality, wantQuality[d.ItemID])
		}
	}
	if depth.Quality != "COMMON" {
		t.Errorf("depth quality = %q, want COMMON", depth.Quality)
	}
	if len(crafts.Crafts) == 0 || crafts.Crafts[0].ProductItemID <= 0 {
		t.Errorf("first craft lacks product_item_id: %+v", crafts.Crafts)
	}
	if got := fake.Total(); got != panelFieldsRequests {
		t.Errorf("requests = %d, want %d (the fields must add none)", got, panelFieldsRequests)
	}
}
