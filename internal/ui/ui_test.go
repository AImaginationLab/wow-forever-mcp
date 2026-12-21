package ui

import (
	"io/fs"
	"path"
	"regexp"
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

// shippedPanelSinks matches network calls and HTML or code sinks. None may
// appear in a built panel: the bundle is what ships, library code included.
var shippedPanelSinks = regexp.MustCompile(`\bfetch\s*\(|new\s+(WebSocket|XMLHttpRequest|EventSource|(Shared)?Worker)\b|sendBeacon\s*\(|importScripts|\bimport\s*\(|<(link|img|iframe|object|embed|base)\b|\b(src|href)\s*=|@import|url\(\s*["']?(https?:)?//|innerHTML|outerHTML|insertAdjacentHTML|document\.write|createContextualFragment|DOMParser|srcdoc|setHTMLUnsafe`)

// panelCSP is the policy each panel carries in its own head. It blocks
// connections and frames even for a host that sends no policy.
const panelCSP = `<meta http-equiv="Content-Security-Policy" content="connect-src 'none'; frame-src 'none'; worker-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"`

func TestShippedPanelsHaveNoNetworkOrHTMLSinks(t *testing.T) {
	files, err := fs.Glob(panels, "panels/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("no panels found: %v", err)
	}
	for _, f := range files {
		b, err := fs.ReadFile(panels, f)
		if err != nil {
			t.Fatal(err)
		}
		if m := shippedPanelSinks.FindIndex(b); m != nil {
			from := max(0, m[0]-30)
			t.Errorf("%s contains %q (context %q)", f, b[m[0]:m[1]], b[from:min(len(b), m[1]+30)])
		}
	}
}

func TestShippedPanelsStartWithTheCSPMeta(t *testing.T) {
	files, _ := fs.Glob(panels, "panels/*.html")
	for _, f := range files {
		b, err := fs.ReadFile(panels, f)
		if err != nil {
			t.Fatal(err)
		}
		_, after, ok := strings.Cut(string(b), "<head>")
		if !ok || !strings.HasPrefix(strings.TrimSpace(after), panelCSP) {
			t.Errorf("%s: the CSP meta tag is not the first element in <head>", f)
		}
	}
}

func TestSinkPatternMatches(t *testing.T) {
	for _, s := range []string{"fetch(u)", "new WebSocket(u)", "<img src=x>", "a.innerHTML=1", "import('x')", "<link rel=x>", "href=x", "@import x", "url(//x)", "navigator.sendBeacon(u)"} {
		if !shippedPanelSinks.MatchString(s) {
			t.Errorf("pattern misses %q", s)
		}
	}
	for _, s := range []string{"fetch/XHR/WebSocket)", "importance", "prefetch"} {
		if shippedPanelSinks.MatchString(s) {
			t.Errorf("pattern matches %q", s)
		}
	}
}
