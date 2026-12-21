import { callOnce, guarded, whenDone } from "../../shared/calls";
import { countColumn, itemColumn, moneyColumn, nameColumn, textColumn } from "../../shared/columns";
import { characterName, formatCount, isRecord, num, records, str, strings, type Row } from "../../shared/data";
import { renderDepth } from "../../shared/depth";
import { el } from "../../shared/dom";
import { panelHeader } from "../../shared/header";
import { notesFooter } from "../../shared/notes";
import type { PanelContext } from "../../shared/panel";
import { sortableTable, type Column } from "../../shared/table";

type Layout = {
  key: "deals" | "flips" | "crafts" | "materials";
  title: (data: Row) => string;
  columns: Column<Row>[];
  // The wow_market_depth arguments for a row, without house_id; null: no drawer.
  depthArgs: (row: Row) => Record<string, number> | null;
};

const dealColumn: Column<Row> = {
  key: "deal",
  label: "Deal",
  align: "right",
  sort: (r) => (r.deal === true ? (num(r.deal_units) ?? 0) : null),
  cell: (r) => {
    if (r.deal !== true) return el("span", { class: "muted" }, "No");
    const units = num(r.deal_units);
    return units ? `Yes (${formatCount(units)})` : "Yes";
  },
};

// "Crafts for Testy-Mctestface", or the bare title without a character.
const forCharacter = (title: string) => (d: Row) => (str(d.character) ? `${title} for ${characterName(str(d.character))}` : title);

const itemOnly = (r: Row) => {
  const id = num(r.item_id);
  return id ? { item_id: id } : null;
};

const layouts: Layout[] = [
  {
    key: "deals",
    title: () => "Deals",
    columns: [
      itemColumn({ quality: true }),
      countColumn("units", "Units", "units"),
      moneyColumn("cost", "Cost", "cost"),
      moneyColumn("profit", "Profit", "profit"),
      countColumn("listed", "Listed", "listed_quantity"),
    ],
    depthArgs: (r) => {
      const args = itemOnly(r);
      const units = num(r.units);
      return args && units ? { ...args, quantity: units } : args;
    },
  },
  {
    key: "flips",
    title: () => "Vendor flips",
    columns: [
      itemColumn(),
      moneyColumn("vendor", "Vendor price", "vendor_price_per_unit"),
      moneyColumn("market", "Market", "market_unit_price"),
      moneyColumn("profit", "Profit each", "profit_per_unit"),
      countColumn("listed", "Listed", "listed_quantity"),
    ],
    depthArgs: itemOnly,
  },
  {
    key: "crafts",
    title: forCharacter("Crafts"),
    columns: [
      nameColumn("recipe", "Recipe", (r) => str(r.name), { lines: (r) => [str(r.reason), str(r.note)] }),
      textColumn("product", "Product", "product"),
      moneyColumn("cost", "Cost", "cost", { missing: "unknown", reason: "reason" }),
      moneyColumn("profit", "Profit", "profit", { missing: "unknown", reason: "reason" }),
      countColumn("margin", "Margin", "margin_pct", "%"),
      countColumn("listed", "Listed", "product_listed"),
    ],
    depthArgs: (r) => {
      const id = num(r.product_item_id);
      return id ? { item_id: id } : null;
    },
  },
  {
    key: "materials",
    title: forCharacter("Materials"),
    columns: [
      itemColumn(),
      moneyColumn("cheapest", "Cheapest", "cheapest_unit_price"),
      moneyColumn("market", "Market", "market_unit_price"),
      countColumn("listed", "Listed", "listed_quantity"),
      dealColumn,
    ],
    depthArgs: itemOnly,
  },
];

// renderMarket draws the Market panel for wow_find_deals, wow_vendor_flips,
// wow_character_crafts and wow_profession_materials. A row click opens the
// item's market depth in a drawer under it; a depth that loaded is kept, a
// failed one is called again on the next open.
export function renderMarket(data: unknown, ctx: PanelContext): Node {
  if (!isRecord(data)) throw new Error("market: not an object");
  const layout = layouts.find((l) => Array.isArray(data[l.key]));
  if (!layout) throw new Error("market: unknown result");

  const house = num(data.house_id);
  const calls = callOnce(ctx.call);

  const toggle = (row: Row, tr: HTMLTableRowElement): void => {
    const open = tr.nextElementSibling;
    if (open instanceof HTMLTableRowElement && open.classList.contains("drawer")) {
      open.remove();
      tr.setAttribute("aria-expanded", "false");
      return;
    }
    const args = layout.depthArgs(row);
    if (!args) return;
    const cell = document.createElement("td");
    cell.colSpan = layout.columns.length;
    tr.after(el("tr", { class: "drawer" }, cell));
    tr.setAttribute("aria-expanded", "true");

    const callArgs = house === null ? args : { ...args, house_id: house };
    const key = JSON.stringify(callArgs);
    const showError = (text: string): void => cell.replaceChildren(el("p", { class: "error" }, text));
    const kept = calls.cached(key);
    if (kept) {
      guarded(() => cell.append(renderDepth(kept)), showError);
      return;
    }
    cell.append(el("p", { class: "status" }, "Loading market depth…"));
    whenDone(calls.run(key, "wow_market_depth", callArgs), (depth) => cell.replaceChildren(renderDepth(depth)), showError);
  };

  const table = sortableTable(layout.columns, records(data[layout.key]), {
    empty: "Nothing found right now.",
    onRowClick: toggle,
    canClick: (row) => layout.depthArgs(row) !== null,
  });
  return el(
    "div",
    { class: "market" },
    panelHeader(layout.title(data), data),
    table,
    notesFooter(strings(data.notes), str(data.warning)),
  );
}
