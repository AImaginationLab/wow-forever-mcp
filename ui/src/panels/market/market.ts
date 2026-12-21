import type { CallToolResult } from "@modelcontextprotocol/client";
import { formatCount, isRecord, num, records, str, type Row } from "../../shared/data";
import { renderDepth } from "../../shared/depth";
import { el } from "../../shared/dom";
import { moneyCopper, moneyText } from "../../shared/money";
import { errorText, type PanelContext } from "../../shared/panel";
import { qualityClass } from "../../shared/quality";
import { sortableTable, type Column } from "../../shared/table";

const NONE = "—";
const FALLBACK = "Something went wrong.";

type Layout = {
  key: "deals" | "flips" | "crafts" | "materials";
  title: (data: Row) => string;
  columns: Column<Row>[];
  // The wow_market_depth arguments for a row, without house_id; null: no drawer.
  depthArgs: (row: Row) => Record<string, number> | null;
};

const itemName = (r: Row): string => str(r.name) || `Item ${num(r.item_id) ?? "?"}`;

function itemColumn(withQuality: boolean): Column<Row> {
  return {
    key: "item",
    label: "Item",
    sort: itemName,
    cell: (r) => el("span", { class: withQuality ? qualityClass(str(r.quality)) : "", title: itemName(r) }, itemName(r)),
  };
}

function textColumn(key: string, label: string, field: string, titleField?: string): Column<Row> {
  return {
    key,
    label,
    sort: (r) => str(r[field]) || null,
    cell: (r) => el("span", { title: titleField ? str(r[titleField]) : str(r[field]) }, str(r[field]) || NONE),
  };
}

function moneyColumn(key: string, label: string, field: string, missing = NONE, reasonField?: string): Column<Row> {
  return {
    key,
    label,
    align: "right",
    sort: (r) => moneyCopper(r[field]),
    cell: (r) => {
      const text = moneyText(r[field]);
      if (text !== null) return text;
      return el("span", { class: "muted", title: reasonField ? str(r[reasonField]) : "" }, missing);
    },
  };
}

function countColumn(key: string, label: string, field: string, suffix = ""): Column<Row> {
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

// "testy-mctestface" -> "Testy-Mctestface"
function characterName(data: Row): string {
  return str(data.character)
    .split("-")
    .map((p) => p.charAt(0).toUpperCase() + p.slice(1))
    .join("-");
}

const itemOnly = (r: Row) => {
  const id = num(r.item_id);
  return id ? { item_id: id } : null;
};

const layouts: Layout[] = [
  {
    key: "deals",
    title: () => "Deals",
    columns: [
      itemColumn(true),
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
      itemColumn(false),
      moneyColumn("vendor", "Vendor price", "vendor_price_per_unit"),
      moneyColumn("market", "Market", "market_unit_price"),
      moneyColumn("profit", "Profit each", "profit_per_unit"),
      countColumn("listed", "Listed", "listed_quantity"),
    ],
    depthArgs: itemOnly,
  },
  {
    key: "crafts",
    title: (d) => (str(d.character) ? "Crafts for " + characterName(d) : "Crafts"),
    columns: [
      textColumn("recipe", "Recipe", "name", "note"),
      textColumn("product", "Product", "product"),
      moneyColumn("cost", "Cost", "cost", "unknown", "reason"),
      moneyColumn("profit", "Profit", "profit", "unknown", "reason"),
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
    title: (d) => (str(d.character) ? "Materials for " + characterName(d) : "Materials"),
    columns: [
      itemColumn(false),
      moneyColumn("cheapest", "Cheapest", "cheapest_unit_price"),
      moneyColumn("market", "Market", "market_unit_price"),
      countColumn("listed", "Listed", "listed_quantity"),
      dealColumn,
    ],
    depthArgs: itemOnly,
  },
];

function header(title: string, data: Row): HTMLElement {
  const house = num(data.house_id);
  const label = str(data.house_label);
  const where = house === null ? "" : `on House ${house}` + (label ? ` (${label})` : "");
  const snapshot = str(data.snapshot_time);
  const when = snapshot ? new Date(snapshot) : null;
  const time =
    when && !Number.isNaN(when.getTime())
      ? el("span", { class: "snapshot", title: snapshot }, "Snapshot " + when.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" }))
      : null;
  return el("header", { class: "panel-head" }, el("h1", {}, title), el("p", { class: "sub" }, el("span", {}, where), time));
}

function footer(data: Row): HTMLElement | null {
  const warning = str(data.warning);
  const notes = (Array.isArray(data.notes) ? data.notes.map(str) : []).filter((n) => n !== "");
  if (!warning && notes.length === 0) return null;
  return el(
    "footer",
    { class: "panel-foot" },
    warning ? el("p", { class: "warning" }, warning) : null,
    ...notes.map((n) => el("p", { class: "note" }, n)),
  );
}

function rejectionText(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  if (typeof err === "string" && err) return err;
  return FALLBACK;
}

function depthResult(result: CallToolResult): Node {
  if (result.isError || result.structuredContent === undefined) {
    return el("p", { class: "error" }, errorText(result));
  }
  return renderDepth(result.structuredContent);
}

// renderMarket draws the Market panel for wow_find_deals, wow_vendor_flips,
// wow_character_crafts and wow_profession_materials. A row click opens the
// item's market depth in a drawer under it; each row calls at most once.
export function renderMarket(data: unknown, ctx: PanelContext): Node {
  if (!isRecord(data)) throw new Error("market: not an object");
  const layout = layouts.find((l) => Array.isArray(data[l.key]));
  if (!layout) throw new Error("market: unknown result");

  const house = num(data.house_id);
  const results = new WeakMap<Row, CallToolResult>();
  const inflight = new WeakMap<Row, Promise<CallToolResult>>();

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

    const done = results.get(row);
    if (done) {
      cell.append(depthResult(done));
      return;
    }
    cell.append(el("p", { class: "status" }, "Loading market depth…"));
    let pending = inflight.get(row);
    if (!pending) {
      let call: Promise<CallToolResult>;
      try {
        call = ctx.call("wow_market_depth", house === null ? args : { ...args, house_id: house });
      } catch (err) {
        call = Promise.reject(err);
      }
      // Only results are kept: after a failed call, opening the row again retries.
      pending = call
        .then((result) => {
          results.set(row, result);
          return result;
        })
        .finally(() => inflight.delete(row));
      inflight.set(row, pending);
    }
    pending.then(
      (result) => cell.replaceChildren(depthResult(result)),
      (err: unknown) => cell.replaceChildren(el("p", { class: "error" }, rejectionText(err))),
    );
  };

  const table = sortableTable(layout.columns, records(data[layout.key]), {
    empty: "Nothing found right now.",
    onRowClick: toggle,
    canClick: (row) => layout.depthArgs(row) !== null,
  });
  return el("div", { class: "market" }, header(layout.title(data), data), table, footer(data));
}
