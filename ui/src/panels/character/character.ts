import type { CallToolResult } from "@modelcontextprotocol/client";
import { isRecord, num, records, str, type Row } from "../../shared/data";
import { el } from "../../shared/dom";
import { errorText, type PanelContext } from "../../shared/panel";
import { qualityClass } from "../../shared/quality";

const NONE = "—";
const FALLBACK = "Something went wrong.";

type TabKey = "gear" | "professions" | "house";

const tabs: { key: TabKey; label: string; tool: string }[] = [
  { key: "gear", label: "Gear", tool: "wow_get_character_equipment" },
  { key: "professions", label: "Professions", tool: "wow_get_character_professions" },
  { key: "house", label: "Auction house", tool: "wow_find_auction_house" },
];

function rejectionText(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string" && err) return err;
  return FALLBACK;
}

const capitalize = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1);

// "MAIN_HAND" -> "Main hand"
const slotName = (slot: string): string => capitalize(slot.replace(/_/g, " ").toLowerCase());

// "alliance" + "PvP" -> "Alliance · PvP", like the server's house label.
function houseLabel(h: Row): string {
  return [capitalize(str(h.faction)), str(h.unofficial_realm_type)].filter((p) => p !== "").join(" · ");
}

function notes(data: Row): HTMLElement[] {
  const lines = [...(Array.isArray(data.notes) ? data.notes : []), data.note, data.keep_it].map(str).filter((n) => n !== "");
  const warning = str(data.warning);
  return [...(warning ? [el("p", { class: "warning" }, warning)] : []), ...lines.map((n) => el("p", { class: "note" }, n))];
}

function table(heads: string[], rows: (Node | string)[][]): HTMLElement {
  return el(
    "table",
    {},
    el("thead", {}, el("tr", {}, ...heads.map((h) => el("th", {}, h)))),
    el("tbody", {}, ...rows.map((r) => el("tr", {}, ...r.map((c) => el("td", {}, c))))),
  );
}

function gearView(data: Row): Node[] {
  const items = records(data.items);
  if (items.length === 0) return [el("p", { class: "status" }, "No equipment."), ...notes(data)];
  const rows = items.map((i) => {
    const name = str(i.name) || `Item ${num(i.item_id) ?? "?"}`;
    const level = num(i.item_level);
    return [slotName(str(i.slot)), el("span", { class: qualityClass(str(i.quality)), title: name }, name), level === null ? NONE : String(level)];
  });
  return [table(["Slot", "Item", "Item level"], rows), ...notes(data)];
}

function professionsView(data: Row): Node[] {
  const list = records(data.professions);
  if (list.length === 0) return [el("p", { class: "status" }, "No professions."), ...notes(data)];
  const rows = list.map((p) => {
    const points = num(p.skill_points) ?? 0;
    const max = num(p.max_skill_points);
    const bar = el("div", { class: "bar" });
    bar.style.width = max ? `${Math.min(100, (points / max) * 100)}%` : "0%";
    const skill = el("div", { class: "skill" }, el("div", { class: "track" }, bar), el("span", {}, max === null ? String(points) : `${points} / ${max}`));
    const recipes = Array.isArray(p.known_recipes) ? p.known_recipes.length : 0;
    return [str(p.name) || NONE, skill, String(recipes)];
  });
  return [table(["Profession", "Skill", "Recipes"], rows), ...notes(data)];
}

function houseLine(prefix: string, h: Row): HTMLElement {
  const id = num(h.id);
  return el("p", { class: "house-line" }, el("strong", {}, prefix), `${id === null ? NONE : id} ${str(h.name)}`.trim(), " ", el("span", { class: "muted" }, houseLabel(h)));
}

function houseView(data: Row): Node[] {
  const out: Node[] = [];
  if (isRecord(data.house)) out.push(houseLine("House ", data.house));
  if (isRecord(data.neutral_house)) out.push(houseLine("Neutral alternative: ", data.neutral_house));
  const candidates = records(data.candidates);
  if (!isRecord(data.house) && candidates.length > 0) {
    out.push(
      el("p", { class: "status" }, "No house matched. Candidates:"),
      table(["Id", "Name", "Label"], candidates.map((c) => [String(num(c.id) ?? NONE), str(c.name), houseLabel(c)])),
    );
  } else if (out.length === 0) {
    out.push(el("p", { class: "status" }, "No auction house found."));
  }
  return [...out, ...notes(data)];
}

const views: Record<TabKey, (data: Row) => Node[]> = { gear: gearView, professions: professionsView, house: houseView };

function openingTab(data: Row): TabKey | null {
  if (Array.isArray(data.items)) return "gear";
  if (Array.isArray(data.professions)) return "professions";
  if ("house" in data || "candidates" in data) return "house";
  return null;
}

const isProfile = (data: Row): boolean => num(data.level) !== null;

// The left part of the line under the name: level, race and class, faction, guild.
function headerLeft(profile: Row): string {
  const level = num(profile.level);
  const base = [level === null ? "" : `Level ${level}`, str(profile.race), str(profile.class)].filter((p) => p !== "").join(" ");
  return [base, str(profile.faction), str(profile.guild) ? `<${str(profile.guild)}>` : ""].filter((p) => p !== "").join(" · ");
}

function headerLastLogin(profile: Row): HTMLElement | null {
  const login = str(profile.last_login);
  const when = login ? new Date(login) : null;
  if (!when || Number.isNaN(when.getTime())) return null;
  return el("span", { title: login }, "Last login " + when.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" }));
}

// renderCharacter draws the Character panel for wow_get_character,
// wow_get_character_equipment, wow_get_character_professions and
// wow_find_auction_house. The tab for the opening result starts filled; the
// others call their tool on first open. Failed calls are never cached.
export function renderCharacter(data: unknown, ctx: PanelContext): Node {
  if (!isRecord(data)) throw new Error("character: not an object");
  const opening = isProfile(data) ? "profile" : openingTab(data);
  if (opening === null) throw new Error("character: unknown result");
  const slug = str(data.character);

  const cache = new Map<string, Row>();
  const inflight = new Map<string, Promise<Row>>();
  let profile: Row | null = opening === "profile" ? data : null;
  let profileError = "";
  if (opening !== "profile") cache.set(opening, data);

  // One call per key at a time; only successes are kept.
  const fetchRow = (key: string, tool: string): Promise<Row> => {
    const done = cache.get(key);
    if (done) return Promise.resolve(done);
    let pending = inflight.get(key);
    if (!pending) {
      let call: Promise<CallToolResult>;
      try {
        call = ctx.call(tool, { character: slug });
      } catch (err) {
        call = Promise.reject(err);
      }
      pending = call
        .then((result) => {
          if (result.isError || !isRecord(result.structuredContent)) throw new Error(errorText(result));
          cache.set(key, result.structuredContent);
          return result.structuredContent;
        })
        .finally(() => inflight.delete(key));
      inflight.set(key, pending);
    }
    return pending;
  };

  const title = el("h1", {}, slug);
  const sub = el("p", { class: "sub" });
  const problem = el("p", { class: "small error" });
  const head = el("header", { class: "panel-head" }, title, sub);
  const drawHead = (): void => {
    title.textContent = profile ? [str(profile.name), str(profile.surname)].filter((p) => p !== "").join(" ") || slug : slug;
    sub.replaceChildren(...(profile ? [el("span", {}, headerLeft(profile)), headerLastLogin(profile)] : []).filter((p): p is HTMLElement => p !== null));
    problem.textContent = profileError;
    if (profileError) head.append(problem);
    else problem.remove();
  };
  const loadProfile = (): void => {
    if (profile || inflight.has("profile")) return;
    fetchRow("profile", "wow_get_character").then(
      (row) => {
        profile = row;
        profileError = "";
        drawHead();
      },
      (err: unknown) => {
        profileError = rejectionText(err);
        drawHead();
      },
    );
  };

  const bar = el("div", { class: "tabs" });
  bar.setAttribute("role", "tablist");
  const body = el("div", {});
  body.setAttribute("role", "tabpanel");
  let active: TabKey | null = opening === "profile" ? null : opening;

  const buttons = tabs.map((t) => {
    const b = el("button", {}, t.label);
    b.setAttribute("type", "button");
    b.setAttribute("role", "tab");
    b.addEventListener("click", () => select(t.key));
    return b;
  });
  bar.append(...buttons);

  const select = (key: TabKey): void => {
    const tab = tabs.find((t) => t.key === key)!;
    active = key;
    tabs.forEach((t, i) => buttons[i]!.setAttribute("aria-selected", String(t.key === key)));
    loadProfile();
    const cached = cache.get(key);
    if (cached) {
      body.replaceChildren(...views[key](cached));
      return;
    }
    body.replaceChildren(el("p", { class: "status" }, "Loading…"));
    fetchRow(key, tab.tool).then(
      (row) => {
        if (active === key) body.replaceChildren(...views[key](row));
      },
      (err: unknown) => {
        if (active === key) body.replaceChildren(el("p", { class: "small error" }, rejectionText(err)));
      },
    );
  };

  drawHead();
  if (active) {
    select(active);
  } else {
    buttons.forEach((b) => b.setAttribute("aria-selected", "false"));
    body.append(el("p", { class: "status" }, "Choose a tab."));
  }
  return el("div", { class: "character" }, head, bar, body);
}
