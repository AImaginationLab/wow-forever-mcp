import { el } from "./dom";

export type Column<T> = {
  key: string;
  label: string;
  sort?: (row: T) => number | string | null;
  cell: (row: T) => Node | string;
  align?: "left" | "right";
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
        const td = el("td", { class: c.align === "right" ? "num" : "" }, c.cell(row));
        tr.append(td);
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
    for (const th of headRow.children) {
      const active = th.getAttribute("data-key") === sortKey;
      th.setAttribute("aria-sort", active ? (dir === 1 ? "ascending" : "descending") : "none");
    }
  }

  for (const c of columns) {
    const th = el("th", { class: c.align === "right" ? "num" : "" }, c.label);
    th.setAttribute("data-key", c.key);
    if (c.sort) {
      th.classList.add("sortable");
      th.addEventListener("click", () => {
        if (sortKey === c.key) dir = dir === 1 ? -1 : 1;
        else {
          sortKey = c.key;
          dir = 1;
        }
        render();
      });
    }
    headRow.append(th);
  }
  render();
  return table;
}
