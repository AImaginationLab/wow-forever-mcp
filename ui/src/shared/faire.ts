import { countColumn, itemName, moneyColumn, nameColumn, textColumn } from "./columns";
import { isRecord, num, records, str, strings, type Row } from "./data";
import { calendarDate } from "./dates";
import { el } from "./dom";
import { notesFooter } from "./notes";
import { sortableTable, type Column } from "./table";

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

const deckColumns: Column<Row>[] = [
  nameColumn("deck", "Deck", (r) => str(r.name), { lines: (r) => [str(r.trinket), str(r.note)] }),
  moneyColumn("cards", "Cards cost", "cards_cost"),
  moneyColumn("after", "Deck after cut", "deck_after_cut"),
  moneyColumn("net", "Net", "net"),
  textColumn("verdict", "Verdict", "verdict"),
];

// "Short by 5", or nothing.
function shortBy(r: Row): string {
  const short = num(r.short_by);
  return short ? `Short by ${short}` : "";
}

const turnInColumns: Column<Row>[] = [
  nameColumn("item", "Item", itemName, { lines: (r) => [shortBy(r), str(r.rep_requirement), str(r.note)] }),
  countColumn("qty", "Qty", "qty"),
  countColumn("tickets", "Tickets", "tickets"),
  moneyColumn("per", "Per ticket", "cost_per_ticket"),
];

// renderFaire draws a wow_darkmoon_faire result: the schedule, the decks, the
// turn-ins and the notes. It makes no calls.
export function renderFaire(data: unknown): Node {
  if (!isRecord(data)) throw new Error("faire: not an object");
  const schedule = isRecord(data.schedule) ? data.schedule : null;
  return el(
    "div",
    { class: "faire" },
    schedule ? scheduleLine(schedule) : null,
    el("h2", {}, "Decks"),
    sortableTable(deckColumns, records(data.decks), { empty: "No decks." }),
    el("h2", {}, "Prize ticket turn-ins"),
    sortableTable(turnInColumns, records(data.turn_ins), { empty: "No turn-ins." }),
    notesFooter([str(schedule?.note), ...strings(data.notes)]),
  );
}
