package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

// connect starts the real server against the fake Blizzard API and returns
// a client session over the SDK's in-memory transport.
func connect(t *testing.T, defaultHouse int64) (*mcp.ClientSession, *blizzardtest.Server) {
	t.Helper()
	return connectBudget(t, defaultHouse, 5000)
}

// connectBudget is connect with an hourly request cap.
func connectBudget(t *testing.T, defaultHouse int64, perHour int) (*mcp.ClientSession, *blizzardtest.Server) {
	t.Helper()
	fake := blizzardtest.New(t)
	svc := wow.New(fake.Client(t, 50, perHour), "us", nil)
	srv := New(Options{Service: svc, DefaultHouse: defaultHouse, Version: "test"})
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "test"}, nil)
	must(mcp.AddSendingCustomMethod[*skillsListParams, *skillsListResult](client, "skills/list"))
	must(mcp.AddSendingCustomMethod[*skillsGetParams, *skillsGetResult](client, "skills/get"))
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cs.Close()
		_ = ss.Wait()
	})
	return cs, fake
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", name, err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// structured decodes structuredContent into out.
func structured(t *testing.T, res *mcp.CallToolResult, out any) {
	t.Helper()
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("structuredContent: %v", err)
	}
}

func wantOK(t *testing.T, name string, res *mcp.CallToolResult, wantInSummary string) {
	t.Helper()
	if res.IsError {
		t.Fatalf("%s: unexpected tool error: %s", name, text(res))
	}
	if res.StructuredContent == nil {
		t.Errorf("%s: no structuredContent", name)
	}
	if len(res.Content) != 2 {
		t.Fatalf("%s: want summary + JSON text blocks, got %d", name, len(res.Content))
	}
	summary := res.Content[0].(*mcp.TextContent).Text
	t.Logf("%s -> %s", name, summary)
	if !strings.Contains(summary, wantInSummary) {
		t.Errorf("%s: summary %q lacks %q", name, summary, wantInSummary)
	}
	var js any
	if err := json.Unmarshal([]byte(res.Content[1].(*mcp.TextContent).Text), &js); err != nil {
		t.Errorf("%s: second text block is not JSON: %v", name, err)
	}
}

func wantToolError(t *testing.T, name string, res *mcp.CallToolResult, wantInMessage string) {
	t.Helper()
	t.Logf("%s -> %s", name, text(res))
	if !res.IsError {
		t.Fatalf("%s: want isError, got %s", name, text(res))
	}
	if !strings.Contains(text(res), wantInMessage) {
		t.Errorf("%s: error %q lacks %q", name, text(res), wantInMessage)
	}
	if strings.Contains(text(res), blizzardtest.ClientSecret) || strings.Contains(text(res), blizzardtest.Token) {
		t.Errorf("%s: error leaks a credential", name)
	}
}

var phase1Tools = []string{
	"wow_list_auction_houses", "wow_search_items", "wow_get_item", "wow_get_recipe",
	"wow_get_auction_prices", "wow_get_character", "wow_get_character_professions", "wow_get_character_equipment",
	"wow_find_auction_house",
}

func TestListToolsSchemasAndAnnotations(t *testing.T) {
	cs, _ := connect(t, 0)
	res, err := cs.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		byName[tool.Name] = tool
	}
	for _, name := range allTools {
		tool := byName[name]
		if tool == nil {
			t.Errorf("missing tool %s", name)
			continue
		}
		a := tool.Annotations
		openWorld := name != "wow_holidays" // pure date maths, no outside calls
		if a == nil || !a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint ||
			!a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint != openWorld {
			t.Errorf("%s: annotations %+v", name, a)
		}
		if tool.Description == "" || len(tool.Description) > 700 || tool.Title == "" {
			t.Errorf("%s: description/title missing or too long", name)
		}
		in, _ := json.Marshal(tool.InputSchema)
		out, _ := json.Marshal(tool.OutputSchema)
		if !strings.Contains(string(in), `"type":"object"`) || !strings.Contains(string(in), `"additionalProperties":false`) {
			t.Errorf("%s: input schema %s", name, in)
		}
		if tool.OutputSchema == nil || !strings.Contains(string(out), `"properties"`) {
			t.Errorf("%s: output schema %s", name, out)
		}
	}
	if len(res.Tools) != len(allTools) {
		t.Errorf("got %d tools, want %d", len(res.Tools), len(allTools))
	}
	in, _ := json.Marshal(byName["wow_get_auction_prices"].InputSchema)
	for _, want := range []string{`"maxItems":25`, `"minItems":1`, `"maximum":2147483647`, `"default":1`} {
		if !strings.Contains(string(in), want) {
			t.Errorf("prices input schema lacks %s: %s", want, in)
		}
	}
}

func TestCallPhase1Tools(t *testing.T) {
	cs, _ := connect(t, 0)
	c := blizzardtest.Character

	wantOK(t, "houses", call(t, cs, "wow_list_auction_houses", nil), "unofficial")
	wantOK(t, "search", call(t, cs, "wow_search_items", map[string]any{"query": "testcloth", "limit": 5}), "1001 Testcloth Bolt")
	wantOK(t, "item", call(t, cs, "wow_get_item", map[string]any{"item_id": 1001}), "80c each")
	wantOK(t, "recipe", call(t, cs, "wow_get_recipe", map[string]any{"recipe_id": 501}), "3 x Testcloth Bolt")

	res := call(t, cs, "wow_get_auction_prices", map[string]any{"item_ids": []int{1001, 1002, 4242}, "house_id": 116})
	wantOK(t, "prices", res, "1001: cheapest 1s 0c")
	var p wow.Prices
	structured(t, res, &p)
	if len(p.Items) != 3 || p.Items[1].Cheapest.Copper != 1234567 || p.Items[2].Listed {
		t.Errorf("prices: %+v", p.Items)
	}

	res = call(t, cs, "wow_get_character", map[string]any{"character": "Testy-Mctestface"})
	wantOK(t, "character", res, "level 60 Gnome Mage")
	var ch wow.Character
	structured(t, res, &ch)
	if ch.Guild != "The Unit Testers" || ch.Character != c {
		t.Errorf("character: %+v", ch)
	}
	wantOK(t, "professions", call(t, cs, "wow_get_character_professions", map[string]any{"character": c}), "Tailoring 300/300")
	res = call(t, cs, "wow_get_character_equipment", map[string]any{"character": c})
	wantOK(t, "equipment", res, "HEAD Placeholder Helm (ilvl 40")
	var eq wow.Equipment
	structured(t, res, &eq)
	if len(eq.Items) != 3 || eq.Items[2].ItemLevel != nil {
		t.Errorf("equipment: %+v", eq.Items)
	}
}

func TestPhase1ErrorPaths(t *testing.T) {
	cs, _ := connect(t, 0)
	wantToolError(t, "no house", call(t, cs, "wow_get_auction_prices", map[string]any{"item_ids": []int{1001}}), "run the wow-choose-house skill")
	wantToolError(t, "unknown house", call(t, cs, "wow_get_auction_prices", map[string]any{"item_ids": []int{1001}, "house_id": 999}), "wow_list_auction_houses")
	wantToolError(t, "too many ids", call(t, cs, "wow_get_auction_prices", map[string]any{"item_ids": seq(26), "house_id": 116}), "item_ids")
	wantToolError(t, "zero id", call(t, cs, "wow_get_item", map[string]any{"item_id": 0}), "item_id")
	wantToolError(t, "huge id", call(t, cs, "wow_get_item", map[string]any{"item_id": 1 << 40}), "item_id")
	wantToolError(t, "missing item", call(t, cs, "wow_get_item", map[string]any{"item_id": 9999}), "wow_search_items")
	wantToolError(t, "missing recipe", call(t, cs, "wow_get_recipe", map[string]any{"recipe_id": 777}), "no recipe")
	wantToolError(t, "bad character", call(t, cs, "wow_get_character", map[string]any{"character": "../../etc/passwd"}), "/properties/character: pattern")
	wantToolError(t, "digit in character", call(t, cs, "wow_get_character", map[string]any{"character": "test1-mctestface"}), "name-surname")
	wantToolError(t, "unknown character", call(t, cs, "wow_get_character", map[string]any{"character": "nobody-atall"}), "not found")
	wantToolError(t, "short query", call(t, cs, "wow_search_items", map[string]any{"query": "x"}), "query")
	wantToolError(t, "big limit", call(t, cs, "wow_search_items", map[string]any{"query": "test", "limit": 99}), "limit")
	wantToolError(t, "extra argument", call(t, cs, "wow_get_item", map[string]any{"item_id": 1, "url": "https://evil.example"}), "url")
	wantToolError(t, "unknown ruleset", call(t, cs, "wow_list_auction_houses", map[string]any{"ruleset_id": 99}), "ruleset")

	if _, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "wow_delete_everything"}); err == nil {
		t.Error("unknown tool should be a protocol error")
	}
}

func TestDefaultHouse(t *testing.T) {
	cs, _ := connect(t, 116)
	wantOK(t, "default house", call(t, cs, "wow_get_auction_prices", map[string]any{"item_ids": []int{1001}}), "House 116")
}

var allTools = append(append(append([]string{}, phase1Tools...), phase2Tools...), "wow_holidays")

func seq(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
