package ui

import (
	"io/fs"
	"path"
	"strings"
	"testing"
)

func TestEveryPanelIsEmbeddedAndUsed(t *testing.T) {
	files, err := fs.Glob(panels, "panels/*.html")
	if err != nil {
		t.Fatal(err)
	}
	embedded := map[string]bool{}
	for _, f := range files {
		embedded[strings.TrimSuffix(path.Base(f), ".html")] = true
	}
	used := map[string]bool{}
	for tool, panel := range ToolPanels {
		used[panel] = true
		if !embedded[panel] {
			t.Errorf("%s links to panel %q, which has no panels/%s.html", tool, panel, panel)
		}
	}
	for name := range embedded {
		if !used[name] {
			t.Errorf("panels/%s.html is embedded but no tool links to it", name)
		}
	}
}

func TestToolMeta(t *testing.T) {
	if got := URI("market"); got != "ui://wow-forever/market" {
		t.Errorf("URI(market) = %q", got)
	}
	for _, tool := range []string{"wow_find_deals", "wow_vendor_flips", "wow_character_crafts", "wow_profession_materials"} {
		m := ToolMeta(tool)
		u, _ := m["ui"].(map[string]any)
		if u["resourceUri"] != "ui://wow-forever/market" || len(m) != 1 || len(u) != 1 {
			t.Errorf("ToolMeta(%s) = %v", tool, m)
		}
	}
	if m := ToolMeta("wow_get_item"); m != nil {
		t.Errorf("ToolMeta(wow_get_item) = %v, want nil", m)
	}
}
