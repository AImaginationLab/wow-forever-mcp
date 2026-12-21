import { isRecord, num, records, str, type Row } from "./data";
import { calendarDate } from "./dates";
import { el } from "./dom";
import { moneyCopper, moneyText } from "./money";
import { sortableTable, type Column } from "./table";

const NONE = "—";

// "Open now in Mulgore until Jan 10" or "Opens Jan 4 in Elwynn Forest (setup Jan 1)".
function scheduleText(s: Row): string {
  const where = str(s.location) ? ` in ${str(s.location)}` : "";
  if (str(s.status) === "open") return `Open now${where} until ${calendarDate(str(s.closes))}`;
  const setup = str(s.setup) ? ` (setup ${calendarDate(str(s.setup))})` : "";
  return `Opens ${calendarDate(str(s.opens))}${where}${setup}`;
}

function scheduleLine(s: Row): HTMLElement {
  const label = str(s.label);
  return el("p", { class: "schedule" }, scheduleText(s), label ? " " : null, label ? el("span", { class: "badge" }, label) : null);
}

function moneyColumn(key: string, label: string, field: string): Column<Row> {
  return {
    key,
    label,
    align: "right",
    sort: (r) => moneyCopper(r[field]),
    cell: (r) => moneyText(r[field]) ?? el("span", { class: "muted" }, NONE),
  };
}

// The name, with small lines under it.
function nameCell(name: string, lines: string[]): HTMLElement {
  return el("div", {}, el("div", { title: name }, name), ...lines.filter((l) => l !== "").map((l) => el("div", { class: "small" }, l)));
}

const deckColumns: Column<Row>[] = [
  {
    key: "deck",
    label: "Deck",
    sort: (r) => str(r.name),
    cell: (r) => nameCell(str(r.name) || NONE, [str(r.trinket), str(r.note)]),
  },
  moneyColumn("cards", "Cards cost", "cards_cost"),
  moneyColumn("after", "Deck after cut", "deck_after_cut"),
  moneyColumn("net", "Net", "net"),
  {
    key: "verdict",
    label: "Verdict",
    sort: (r) => str(r.verdict) || null,
    cell: (r) => el("span", { title: str(r.verdict) }, str(r.verdict) || NONE),
  },
];

function turnInColumns(): Column<Row>[] {
  const count = (key: string, label: string, field: string): Column<Row> => ({
    key,
    label,
    align: "right",
    sort: (r) => num(r[field]),
    cell: (r) => String(num(r[field]) ?? NONE),
  });
  return [
    {
      key: "item",
      label: "Item",
      sort: (r) => str(r.name),
      cell: (r) => {
        const short = num(r.short_by);
        return nameCell(str(r.name) || `Item ${num(r.item_id) ?? "?"}`, [short ? `Short by ${short}` : "", str(r.rep_requirement), str(r.note)]);
      },
    },
    count("qty", "Qty", "qty"),
    count("tickets", "Tickets", "tickets"),
    moneyColumn("per", "Per ticket", "cost_per_ticket"),
  ];
}

// renderFaire draws a wow_darkmoon_faire result: the schedule, the decks, the
// turn-ins and the notes. It makes no calls.
export function renderFaire(data: unknown): Node {
  if (!isRecord(data)) throw new Error("faire: not an object");
  const schedule = isRecord(data.schedule) ? data.schedule : null;
  const notes = [str(schedule?.note), ...(Array.isArray(data.notes) ? data.notes.map(str) : [])].filter((n) => n !== "");
  return el(
    "div",
    { class: "faire" },
    schedule ? scheduleLine(schedule) : null,
    el("h2", {}, "Decks"),
    sortableTable(deckColumns, records(data.decks), { empty: "No decks." }),
    el("h2", {}, "Prize ticket turn-ins"),
    sortableTable(turnInColumns(), records(data.turn_ins), { empty: "No turn-ins." }),
    notes.length > 0 ? el("footer", { class: "panel-foot" }, ...notes.map((n) => el("p", { class: "note" }, n))) : null,
  );
}
