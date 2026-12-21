import { callOnce, guarded, whenDone } from "../../shared/calls";
import { NONE } from "../../shared/columns";
import { capitalize, isRecord, num, records, str, strings, type Row } from "../../shared/data";
import { el } from "../../shared/dom";
import { scrollBox } from "../../shared/table";
import { notesFooter } from "../../shared/notes";
import type { PanelContext } from "../../shared/panel";
import { qualityClass } from "../../shared/quality";

type TabKey = "gear" | "professions" | "house";

const tabs: { key: TabKey; label: string; tool: string }[] = [
  { key: "gear", label: "Gear", tool: "wow_get_character_equipment" },
  { key: "professions", label: "Professions", tool: "wow_get_character_professions" },
  { key: "house", label: "Auction house", tool: "wow_find_auction_house" },
];

// "MAIN_HAND" -> "Main hand"
const slotName = (slot: string): string => capitalize(slot.replace(/_/g, " ").toLowerCase());

// "alliance" + "PvP" -> "Alliance · PvP", like the server's house label.
function houseLabel(h: Row): string {
  return [capitalize(str(h.faction)), str(h.unofficial_realm_type)].filter((p) => p !== "").join(" · ");
}

// A view's content, then the result's warning and notes.
function withNotes(data: Row, content: Node[]): Node[] {
  const foot = notesFooter([...strings(data.notes), str(data.note), str(data.keep_it)], str(data.warning));
  return foot ? [...content, foot] : content;
}

// A column of the plain tables below: its label and its kind, which sets the
// cell class ("wide" for the column that gets the most room, "num" for
// numbers).
type Head = { label: string; kind?: "wide" | "num" };

function table(heads: Head[], rows: (Node | string)[][]): HTMLElement {
  const cls = (i: number): string => heads[i]?.kind ?? "";
  return scrollBox(
    el(
      "table",
      {},
      el("thead", {}, el("tr", {}, ...heads.map((h, i) => el("th", { class: cls(i) }, h.label)))),
      el("tbody", {}, ...rows.map((r) => el("tr", {}, ...r.map((c, i) => el("td", { class: cls(i) }, c))))),
    ),
  );
}

function gearView(data: Row): Node[] {
  const items = records(data.items);
  if (items.length === 0) return withNotes(data, [el("p", { class: "status" }, "No equipment.")]);
  const rows = items.map((i) => {
    const name = str(i.name) || `Item ${num(i.item_id) ?? "?"}`;
    const level = num(i.item_level);
    return [slotName(str(i.slot)), el("span", { class: qualityClass(str(i.quality)), title: name }, name), level === null ? NONE : String(level)];
  });
  return withNotes(data, [table([{ label: "Slot" }, { label: "Item", kind: "wide" }, { label: "Item level", kind: "num" }], rows)]);
}

function professionsView(data: Row): Node[] {
  const list = records(data.professions);
  if (list.length === 0) return withNotes(data, [el("p", { class: "status" }, "No professions.")]);
  const rows = list.map((p) => {
    const points = num(p.skill_points) ?? 0;
    const max = num(p.max_skill_points);
    const bar = el("div", { class: "bar" });
    bar.style.width = max ? `${Math.max(0, Math.min(100, (points / max) * 100))}%` : "0%";
    const skill = el("div", { class: "skill" }, el("div", { class: "track" }, bar), el("span", {}, max === null ? String(points) : `${points} / ${max}`));
    const recipes = Array.isArray(p.known_recipes) ? p.known_recipes.length : 0;
    return [str(p.name) || NONE, skill, String(recipes)];
  });
  return withNotes(data, [table([{ label: "Profession" }, { label: "Skill", kind: "wide" }, { label: "Recipes", kind: "num" }], rows)]);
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
      table(
        [{ label: "Id", kind: "num" }, { label: "Name", kind: "wide" }, { label: "Label" }],
        candidates.map((c) => [String(num(c.id) ?? NONE), el("span", { title: str(c.name) }, str(c.name)), houseLabel(c)]),
      ),
    );
  } else if (out.length === 0) {
    out.push(el("p", { class: "status" }, "No auction house found."));
  }
  return withNotes(data, out);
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

  const calls = callOnce(ctx.call);
  calls.keep(opening, data);
  let profileError = "";

  const title = el("h1", {}, slug);
  const sub = el("p", { class: "sub" });
  const problem = el("p", { class: "small error" });
  const head = el("header", { class: "panel-head" }, title, sub);
  const drawHead = (): void => {
    const profile = calls.cached("profile");
    title.textContent = profile ? [str(profile.name), str(profile.surname)].filter((p) => p !== "").join(" ") || slug : slug;
    sub.replaceChildren(...(profile ? [el("span", {}, headerLeft(profile)), headerLastLogin(profile)] : []).filter((p): p is HTMLElement => p !== null));
    problem.textContent = profileError;
    if (profileError) head.append(problem);
    else problem.remove();
  };
  const loadProfile = (): void => {
    if (calls.cached("profile") || calls.pending("profile")) return;
    whenDone(
      calls.run("profile", "wow_get_character", { character: slug }),
      () => {
        profileError = "";
        drawHead();
      },
      (text) => {
        profileError = text;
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
    const showError = (text: string): void => {
      if (active === key) body.replaceChildren(el("p", { class: "small error" }, text));
    };
    const cached = calls.cached(key);
    if (cached) {
      guarded(() => body.replaceChildren(...views[key](cached)), showError);
      return;
    }
    body.replaceChildren(el("p", { class: "status" }, "Loading…"));
    whenDone(
      calls.run(key, tab.tool, { character: slug }),
      (row) => {
        if (active === key) body.replaceChildren(...views[key](row));
      },
      showError,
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
