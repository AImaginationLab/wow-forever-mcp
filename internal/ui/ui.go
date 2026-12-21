// Package ui serves the built MCP Apps panels (ui/ in the repo root builds
// them into panels/) and links tools to them.
package ui

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Extension is the MCP Apps extension identifier.
const Extension = "io.modelcontextprotocol/ui"

// MIMEType is the MIME type of an MCP Apps panel.
const MIMEType = "text/html;profile=mcp-app"

//go:embed panels/*.html
var panels embed.FS

// ToolPanels maps a tool to the panel that shows its result.
var ToolPanels = map[string]string{
	"wow_find_deals":                "market",
	"wow_vendor_flips":              "market",
	"wow_character_crafts":          "market",
	"wow_profession_materials":      "market",
	"wow_market_depth":              "depth",
	"wow_get_character":             "character",
	"wow_get_character_equipment":   "character",
	"wow_get_character_professions": "character",
	"wow_find_auction_house":        "character",
	"wow_holidays":                  "holidays",
	"wow_darkmoon_faire":            "faire",
}

// URI is a panel's resource URI.
func URI(panel string) string { return "ui://wow-forever/" + panel }

// ToolMeta is the _meta that links a tool to its panel, or nil when the
// tool has none.
func ToolMeta(tool string) mcp.Meta {
	panel, ok := ToolPanels[tool]
	if !ok {
		return nil
	}
	return mcp.Meta{"ui": map[string]any{"resourceUri": URI(panel)}}
}

// resourceMeta is a panel resource's _meta: no outside domains at all (an
// empty CSP), and a border.
func resourceMeta() mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"csp": map[string]any{}, "prefersBorder": true}}
}

// Register adds one resource per embedded panel.
func Register(s *mcp.Server) error {
	files, err := fs.Glob(panels, "panels/*.html")
	if err != nil {
		return err
	}
	for _, f := range files {
		body, err := panels.ReadFile(f)
		if err != nil {
			return fmt.Errorf("panel %s: %w", f, err)
		}
		name := strings.TrimSuffix(path.Base(f), ".html")
		uri, html := URI(name), string(body)
		s.AddResource(&mcp.Resource{URI: uri, Name: name + " panel", Title: "WoW Forever " + name + " panel",
			MIMEType: MIMEType, Size: int64(len(body)), Meta: resourceMeta()},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{
					{URI: uri, MIMEType: MIMEType, Text: html, Meta: resourceMeta()},
				}}, nil
			})
	}
	return nil
}
