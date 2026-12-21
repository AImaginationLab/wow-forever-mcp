import { formatCount, num, str, type Row } from "./data";
import { el } from "./dom";
import { moneyCopper, moneyText } from "./money";
import { qualityClass } from "./quality";
import type { Column } from "./table";

// Shown for a missing value.
export const NONE = "—";

// An item's name, or "Item <id>" when it has none.
export const itemName = (r: Row): string => str(r.name) || `Item ${num(r.item_id) ?? "?"}`;

// A name with small lines under it. The name can be cut, so it carries its
// full text as a title; the small lines wrap.
export function nameCell(name: string, lines: string[] = [], cls = ""): HTMLElement {
  return el(
    "div",
    { class: "name-cell" },
    el("div", { class: cls ? "name " + cls : "name", title: name }, name),
    ...lines.filter((l) => l !== "").map((l) => el("div", { class: "small" }, l)),
  );
}

type NameOptions = {
  // Small lines under the name.
  lines?: (r: Row) => string[];
  // Colour the name by the row's quality.
  quality?: boolean;
};

// The wide first column: a name, with optional lines under it.
export function nameColumn(key: string, label: string, name: (r: Row) => string, opts: NameOptions = {}): Column<Row> {
  return {
    key,
    label,
    wide: true,
    sort: (r) => name(r) || null,
    cell: (r) => nameCell(name(r) || NONE, opts.lines?.(r) ?? [], opts.quality ? qualityClass(str(r.quality)) : ""),
  };
}

export const itemColumn = (opts: NameOptions = {}): Column<Row> => nameColumn("item", "Item", itemName, opts);

// A text column. The text can be cut, so it is also the title.
export function textColumn(key: string, label: string, field: string): Column<Row> {
  return {
    key,
    label,
    sort: (r) => str(r[field]) || null,
    cell: (r) => {
      const text = str(r[field]);
      return el("span", { title: text }, text || NONE);
    },
  };
}

type MoneyOptions = {
  // Shown when there is no price (default NONE).
  missing?: string;
  // The field whose text explains a missing price, shown as its title.
  reason?: string;
};

// A server Money ({copper, text}) column, sorted by copper.
export function moneyColumn(key: string, label: string, field: string, opts: MoneyOptions = {}): Column<Row> {
  return {
    key,
    label,
    align: "right",
    sort: (r) => moneyCopper(r[field]),
    cell: (r) =>
      moneyText(r[field]) ?? el("span", { class: "muted", title: opts.reason ? str(r[opts.reason]) : "" }, opts.missing ?? NONE),
  };
}

// A number column, with an optional suffix such as "%".
export function countColumn(key: string, label: string, field: string, suffix = ""): Column<Row> {
  return {
    key,
    label,
    align: "right",
    sort: (r) => num(r[field]),
    cell: (r) => {
      const n = num(r[field]);
      return n === null ? NONE : formatCount(n) + suffix;
    },
  };
}
