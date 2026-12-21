import { el } from "./dom";

export type Column<T> = {
  key: string;
  label: string;
  sort?: (row: T) => number | string | null;
  cell: (row: T) => Node | string;
  // Right-aligned columns hold numbers: they size to their content and sort
  // largest first on the first click.
  align?: "left" | "right";
  // The column that gets the larger share of the width (the name).
  wide?: boolean;
};

export type TableOptions<T> = {
  empty: string;
  onRowClick?: (row: T, tr: HTMLTableRowElement) => void;
  // Rows it returns false for get no click handler. Default: every row.
  canClick?: (row: T) => boolean;
};

function compare(a: number | string, b: number | string): number {
  if (typeof a === "number" && typeof b === "number") return a - b;
  return String(a).localeCompare(String(b));
}

const cellClass = <T>(c: Column<T>): string => (c.align === "right" ? "num" : c.wide ? "wide" : "");

// A box that scrolls sideways when a narrow host cuts the table short.
export const scrollBox = (table: HTMLElement): HTMLElement => el("div", { class: "table-scroll" }, table);

export function sortableTable<T>(columns: Column<T>[], rows: T[], opts: TableOptions<T>): HTMLElement {
  if (rows.length === 0) return el("p", { class: "empty" }, opts.empty);

  let sortKey: string | null = null;
  let dir: 1 | -1 = 1;

  const table = el("table");
  const headRow = el("tr");
  const tbody = el("tbody");
  table.append(el("thead", {}, headRow), tbody);

  function render(): void {
    const col = columns.find((c) => c.key === sortKey);
    let ordered = rows;
    if (col?.sort) {
      const keyOf = col.sort;
      const withKey = rows.map((row) => ({ row, k: keyOf(row) }));
      const present = withKey.filter((x) => x.k !== null);
      const missing = withKey.filter((x) => x.k === null);
      present.sort((x, y) => dir * compare(x.k as number | string, y.k as number | string));
      ordered = [...present, ...missing].map((x) => x.row);
    }
    tbody.replaceChildren();
    for (const row of ordered) {
      const tr = document.createElement("tr");
      for (const c of columns) {
        tr.append(el("td", { class: cellClass(c) }, c.cell(row)));
      }
      if (opts.onRowClick && (opts.canClick?.(row) ?? true)) {
        const handler = opts.onRowClick;
        tr.classList.add("clickable");
        tr.tabIndex = 0;
        tr.addEventListener("click", () => handler(row, tr));
        tr.addEventListener("keydown", (e) => {
          if (e.target !== tr || (e.key !== "Enter" && e.key !== " ")) return;
          e.preventDefault();
          handler(row, tr);
        });
      }
      tbody.append(tr);
    }
    for (const th of headRow.querySelectorAll("th[aria-sort]")) {
      const active = th.getAttribute("data-key") === sortKey;
      th.setAttribute("aria-sort", active ? (dir === 1 ? "ascending" : "descending") : "none");
    }
  }

  for (const c of columns) {
    const th = el("th", { class: cellClass(c) });
    th.setAttribute("data-key", c.key);
    if (c.sort) {
      // A button, so the header is reachable and works from the keyboard.
      const button = el("button", { class: "sort" }, c.label);
      button.setAttribute("type", "button");
      button.addEventListener("click", () => {
        if (sortKey === c.key) dir = dir === 1 ? -1 : 1;
        else {
          sortKey = c.key;
          dir = c.align === "right" ? -1 : 1;
        }
        render();
      });
      th.setAttribute("aria-sort", "none");
      th.append(button);
    } else {
      th.append(c.label);
    }
    headRow.append(th);
  }
  render();
  return scrollBox(table);
}
