package server

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
	"github.com/AImaginationLab/wow-forever-mcp/internal/ui"
	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

const maxPanelBytes = 512 * 1024

// uiMeta returns the "ui" object of a _meta field, or nil.
func uiMeta(m mcp.Meta) map[string]any {
	u, _ := m["ui"].(map[string]any)
	return u
}

// wantPanelMeta checks a panel resource's _meta.ui: no CSP domains, and a border.
func wantPanelMeta(t *testing.T, where string, m mcp.Meta) {
	t.Helper()
	u := uiMeta(m)
	csp, ok := u["csp"].(map[string]any)
	if !ok || len(csp) != 0 || u["prefersBorder"] != true {
		t.Errorf("%s: _meta.ui = %v, want an empty csp and prefersBorder true", where, u)
	}
}

// wantUIExtension checks that server capabilities declare MCP Apps with its MIME type.
func wantUIExtension(t *testing.T, where string, caps *mcp.ServerCapabilities) {
	t.Helper()
	if caps == nil {
		t.Fatalf("%s: no capabilities", where)
	}
	ext, _ := caps.Extensions[ui.Extension].(map[string]any)
	types, _ := ext["mimeTypes"].([]any)
	if len(types) != 1 || types[0] != ui.MIMEType {
		t.Errorf("%s: extension %s = %v, want mimeTypes [%s]", where, ui.Extension, caps.Extensions[ui.Extension], ui.MIMEType)
	}
	if caps.Extensions[SkillsExtension] == nil {
		t.Errorf("%s: the skills extension is gone", where)
	}
}

func TestPanelsLinked(t *testing.T) {
	cs, _ := connect(t, 0)
	ctx := context.Background()
	tools, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool
	}
	if len(ui.ToolPanels) == 0 {
		t.Fatal("no tool is linked to a panel")
	}
	for name, panel := range ui.ToolPanels {
		tool := byName[name]
		if tool == nil {
			t.Errorf("ToolPanels names %s, which is not a tool", name)
			continue
		}
		if got, _ := uiMeta(tool.Meta)["resourceUri"].(string); got != ui.URI(panel) {
			t.Errorf("%s: _meta.ui.resourceUri = %q, want %q", name, got, ui.URI(panel))
		}
		if _, flat := tool.Meta["ui/resourceUri"]; flat {
			t.Errorf("%s: uses the deprecated flat ui/resourceUri key", name)
		}
		rr, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: ui.URI(panel)})
		if err != nil {
			t.Fatalf("%s: read %s: %v", name, ui.URI(panel), err)
		}
		if len(rr.Contents) != 1 {
			t.Fatalf("%s: %d contents, want 1", ui.URI(panel), len(rr.Contents))
		}
		c := rr.Contents[0]
		if c.URI != ui.URI(panel) || c.MIMEType != ui.MIMEType {
			t.Errorf("%s: uri %q, mimeType %q", ui.URI(panel), c.URI, c.MIMEType)
		}
		if !strings.HasPrefix(strings.ToLower(c.Text), "<!doctype html>") {
			t.Errorf("%s: text does not start with <!doctype html>: %.40q", ui.URI(panel), c.Text)
		}
		if len(c.Text) > maxPanelBytes {
			t.Errorf("%s: %d bytes, over %d", ui.URI(panel), len(c.Text), maxPanelBytes)
		}
		wantPanelMeta(t, "resources/read "+ui.URI(panel), c.Meta)
	}
	for _, tool := range tools.Tools {
		if _, linked := ui.ToolPanels[tool.Name]; !linked && (tool.Meta["ui"] != nil || tool.Meta["ui/resourceUri"] != nil) {
			t.Errorf("%s has no panel but carries ui meta: %v", tool.Name, tool.Meta)
		}
	}

	list, err := cs.ListResources(ctx, &mcp.ListResourcesParams{})
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]*mcp.Resource{}
	for _, r := range list.Resources {
		listed[r.URI] = r
	}
	for _, panel := range ui.ToolPanels {
		r := listed[ui.URI(panel)]
		if r == nil {
			t.Errorf("resources/list lacks %s", ui.URI(panel))
			continue
		}
		if r.MIMEType != ui.MIMEType || r.Name != panel+" panel" {
			t.Errorf("%s: listed as %q, %q", r.URI, r.Name, r.MIMEType)
		}
		wantPanelMeta(t, "resources/list "+r.URI, r.Meta)
	}

	disc, err := cs.Discover(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantUIExtension(t, "server/discover", disc.Capabilities)
}

// Hosts that open with the 2025-11-25 initialize handshake see the extension too.
func TestPanelsExtensionOnLegacyInitialize(t *testing.T) {
	fake := blizzardtest.New(t)
	srv := New(Options{Service: wow.New(fake.Client(t, 50, 5000), "us", nil)})
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "legacy", Version: "test"}, nil).
		Connect(ctx, ct, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close(); _ = ss.Wait() }()
	init := cs.InitializeResult()
	if init == nil {
		t.Fatal("no initialize result")
	}
	wantUIExtension(t, "initialize", init.Capabilities)
}
