// A local MCP Apps host for checking panels by hand (npm run harness).
// It loads a built panel into a sandboxed iframe through the ext-apps
// AppBridge, sends a fixture as the tool input and result, and answers the
// panel's tools/call requests from the fixtures. Not shipped.
import type { CallToolResult } from "@modelcontextprotocol/client";
import { AppBridge, PostMessageTransport, type McpUiHostContext } from "@modelcontextprotocol/ext-apps/app-bridge";

type Fixture = Record<string, unknown>;

// structuredContent per tool, written by TestWriteUIFixtures.
const fixtureFiles = import.meta.glob<Fixture>("../test/fixtures/*.json", { eager: true, import: "default" });
// The built panels as committed (npm run build first).
const panelFiles = import.meta.glob<string>("../../internal/ui/panels/*.html", { eager: true, query: "?raw", import: "default" });

const baseName = (path: string): string => path.slice(path.lastIndexOf("/") + 1).replace(/\.[^.]+$/, "");
const fixtures = new Map(Object.entries(fixtureFiles).map(([p, v]) => [baseName(p), v]));
const panels = new Map(Object.entries(panelFiles).map(([p, v]) => [baseName(p), v]));

function byId<T extends HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (!node) throw new Error("harness.html lacks #" + id);
  return node as T;
}

const panelSelect = byId<HTMLSelectElement>("panel");
const fixtureSelect = byId<HTMLSelectElement>("fixture");
const themeSelect = byId<HTMLSelectElement>("theme");
const callsSelect = byId<HTMLSelectElement>("calls");
const logBox = byId<HTMLPreElement>("log");

function fill(select: HTMLSelectElement, names: Iterable<string>, wanted: string | null, fallback: string): void {
  for (const name of [...names].sort()) select.append(new Option(name, name));
  const all = [...select.options].map((o) => o.value);
  select.value = wanted && all.includes(wanted) ? wanted : all.includes(fallback) ? fallback : (all[0] ?? "");
}

// The URL keeps the choices, e.g. ?panel=market&fixture=wow_find_deals&theme=dark
const query = new URLSearchParams(location.search);
fill(panelSelect, panels.keys(), query.get("panel"), "market");
fill(fixtureSelect, fixtures.keys(), query.get("fixture"), "wow_find_deals");
themeSelect.value = query.get("theme") === "dark" ? "dark" : "light";
callsSelect.value = ["fixtures", "error", "reject"].includes(query.get("calls") ?? "") ? (query.get("calls") as string) : "fixtures";

function log(line: string): void {
  logBox.append(document.createTextNode(line + "\n"));
}

function hostContext(): McpUiHostContext {
  return {
    theme: themeSelect.value === "dark" ? "dark" : "light",
    displayMode: "inline",
    availableDisplayModes: ["inline"],
    platform: "web",
    locale: navigator.language,
    timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  };
}

function toolResult(tool: string): CallToolResult {
  const data = fixtures.get(tool);
  if (!data) return { isError: true, content: [{ type: "text", text: "The harness has no fixture for " + tool + "." }] };
  return {
    content: [
      { type: "text", text: tool + " (harness fixture)" },
      { type: "text", text: JSON.stringify(data) },
    ],
    structuredContent: data,
  };
}

// The tool input a host would show first: the fixture's house and character.
function toolInput(data: Fixture | undefined): Record<string, unknown> {
  const args: Record<string, unknown> = {};
  if (data && typeof data.house_id === "number") args.house_id = data.house_id;
  if (data && typeof data.character === "string") args.character = data.character;
  return args;
}

let bridge: AppBridge | null = null;

async function load(): Promise<void> {
  const params = new URLSearchParams({ panel: panelSelect.value, fixture: fixtureSelect.value, theme: themeSelect.value, calls: callsSelect.value });
  history.replaceState(null, "", "?" + params.toString());
  document.documentElement.dataset.theme = themeSelect.value;
  logBox.replaceChildren();

  const old = bridge;
  bridge = null;
  await old?.close();

  const iframe = document.createElement("iframe");
  iframe.id = "view";
  iframe.title = "panel";
  iframe.setAttribute("sandbox", "allow-scripts");
  byId("view").replaceWith(iframe);
  const view = iframe.contentWindow;
  if (!view) throw new Error("the iframe has no window");

  const tool = fixtureSelect.value;
  const b = new AppBridge(null, { name: "wow-forever-harness", version: "0.0.0" }, { serverTools: {} }, { hostContext: hostContext() });
  b.oncalltool = async (p) => {
    log("tools/call " + p.name + " " + JSON.stringify(p.arguments ?? {}) + " -> " + callsSelect.value);
    if (callsSelect.value === "reject") throw new Error("The harness rejected this call.");
    if (callsSelect.value === "error") return { isError: true, content: [{ type: "text", text: "The harness answered with an error." }] };
    return toolResult(p.name);
  };
  b.addEventListener("sizechange", ({ height }) => {
    if (height != null) iframe.style.height = height + "px";
  });
  b.addEventListener("initialized", () => {
    log("view initialized; sending " + tool);
    b.sendToolInput({ arguments: toolInput(fixtures.get(tool)) })
      .then(() => b.sendToolResult(toolResult(tool)))
      .catch((err: unknown) => log("sending the tool result failed: " + String(err)));
  });
  await b.connect(new PostMessageTransport(view, view));
  bridge = b;
  iframe.srcdoc = panels.get(panelSelect.value) ?? "<!doctype html><p>No built panel: run npm run build.</p>";
}

themeSelect.addEventListener("change", () => {
  document.documentElement.dataset.theme = themeSelect.value;
  const params = new URLSearchParams(location.search);
  params.set("theme", themeSelect.value);
  history.replaceState(null, "", "?" + params.toString());
  bridge?.setHostContext(hostContext());
});
for (const select of [panelSelect, fixtureSelect, callsSelect]) select.addEventListener("change", () => void load());
byId("reload").addEventListener("click", () => void load());
void load();
