package server

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

func TestSkillsGetWithoutParams(t *testing.T) {
	cs, _ := connect(t, 0)
	ctx := context.Background()
	for _, p := range []*skillsGetParams{nil, {}} {
		_, err := mcp.CallCustomMethod[*skillsGetParams, *skillsGetResult](ctx, cs, "skills/get", p)
		if err == nil || !strings.Contains(err.Error(), "uri") {
			t.Errorf("params %+v: err = %v, want an invalid-params error naming uri", p, err)
		}
	}
	// The server is still alive.
	if _, err := cs.ListTools(ctx, &mcp.ListToolsParams{}); err != nil {
		t.Fatalf("server died: %v", err)
	}
}

func TestPanicRecovery(t *testing.T) {
	var logs bytes.Buffer
	fake := blizzardtest.New(t)
	srv := New(Options{
		Service: wow.New(fake.Client(t, 50, 5000), "us", nil),
		Logger:  slog.New(slog.NewTextHandler(&logs, nil)),
	})
	type in struct {
		X string `json:"x"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "boom"}, func(context.Context, *mcp.CallToolRequest, in) (*mcp.CallToolResult, any, error) {
		panic("secret-payload-123")
	})
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "t"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close(); _ = ss.Wait() }()
	_, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "boom", Arguments: map[string]any{"x": "y"}})
	if err == nil || !strings.Contains(err.Error(), "internal error") {
		t.Errorf("panic: err = %v, want an internal error", err)
	}
	if strings.Contains(err.Error(), "secret-payload-123") || strings.Contains(logs.String(), "secret-payload-123") {
		t.Error("the panic payload must not be returned or logged")
	}
	if !strings.Contains(logs.String(), "panic") {
		t.Errorf("the panic should be logged (type only): %q", logs.String())
	}
	if _, err := cs.ListTools(ctx, &mcp.ListToolsParams{}); err != nil {
		t.Fatalf("server died after a panic: %v", err)
	}
}

func TestPromptHouseNormalised(t *testing.T) {
	h := &handlers{}
	if got, err := h.promptHouse("0116"); err != nil || got != "116" {
		t.Errorf("promptHouse(0116) = %q, %v", got, err)
	}
	if got, err := h.promptHouse("+116"); err != nil || got != "116" {
		t.Errorf("promptHouse(+116) = %q, %v", got, err)
	}
}

func TestSchemaBounds(t *testing.T) {
	cs, _ := connect(t, 0)
	res, err := cs.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		in := mustJSON(t, tool.InputSchema)
		if strings.Contains(in, `"character"`) && !strings.Contains(in, `"pattern":"^[^-\\s]{2,24}-[^-\\s]{2,24}$"`) {
			t.Errorf("%s: character has no pattern: %s", tool.Name, in)
		}
		if strings.Contains(in, `"min_profit_copper"`) && !strings.Contains(in, `"maximum":10000000000000`) {
			t.Errorf("%s: min_profit_copper maximum must match the handler (%d): %s", tool.Name, wow.MaxProfitCopper, in)
		}
	}
	wantToolError(t, "profit over max", call(t, cs, "wow_find_deals", map[string]any{"house_id": 116, "min_profit_copper": wow.MaxProfitCopper + 1}), "min_profit_copper")
}

// A spent hourly budget stops the vendor lookups early: the tool returns
// partial flips and skipped entries, not an error (and never panics).
func TestVendorFlipsWithSpentBudget(t *testing.T) {
	// 6 requests: the token, two snapshots, then 3 item lookups.
	cs, _ := connectBudget(t, blizzardtest.House, 6)
	res := call(t, cs, "wow_vendor_flips", nil)
	if res.IsError {
		t.Fatalf("want partial results, got error: %s", text(res))
	}
	var f wow.VendorFlips
	structured(t, res, &f)
	stopped := 0
	for _, s := range f.Skipped {
		if strings.HasPrefix(s.Reason, "not looked up (stopped early: ") {
			stopped++
		}
	}
	if len(f.Flips) == 0 || len(f.Flips) > 3 || stopped == 0 || !strings.Contains(strings.Join(f.Notes, " "), "stopped early") {
		t.Errorf("flips %d, stopped-early skips %d, notes %v", len(f.Flips), stopped, f.Notes)
	}
}
