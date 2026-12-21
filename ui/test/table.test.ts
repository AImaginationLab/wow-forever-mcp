import { describe, expect, it } from "vitest";
import { sortableTable, type Column } from "../src/shared/table";

type Row = { name: string; n: number | null };
const cols: Column<Row>[] = [
  { key: "name", label: "Name", sort: (r) => r.name, cell: (r) => r.name },
  { key: "n", label: "N", sort: (r) => r.n, cell: (r) => String(r.n), align: "right" },
];
const rows: Row[] = [
  { name: "a", n: 2 },
  { name: "b", n: null },
  { name: "c", n: 9 },
];
const names = (t: HTMLElement) =>
  [...t.querySelectorAll("tbody tr")].map((tr) => tr.firstElementChild?.textContent);
const header = (t: HTMLElement, i: number) => t.querySelectorAll("th")[i] as HTMLElement;
const sortButton = (t: HTMLElement, i: number) => header(t, i).querySelector("button")!;

describe("sortableTable", () => {
  it("shows the empty text with no rows", () => {
    const t = sortableTable(cols, [], { empty: "Nothing here" });
    expect(t.tagName).toBe("P");
    expect(t.textContent).toBe("Nothing here");
  });

  it("puts the table in a box that scrolls sideways on a narrow host", () => {
    const t = sortableTable(cols, rows, { empty: "" });
    expect(t.classList.contains("table-scroll")).toBe(true);
    expect(t.children).toHaveLength(1);
    expect(t.firstElementChild?.tagName).toBe("TABLE");
  });

  it("sorts numbers largest first and text A to Z on the first click, nulls last both ways", () => {
    const t = sortableTable(cols, rows, { empty: "" });
    sortButton(t, 1).click();
    expect(names(t)).toEqual(["c", "a", "b"]);
    sortButton(t, 1).click();
    expect(names(t)).toEqual(["a", "c", "b"]);
    sortButton(t, 0).click();
    expect(names(t)).toEqual(["a", "b", "c"]);
  });

  it("makes sortable headers buttons and marks the sorted one with aria-sort", () => {
    const t = sortableTable([...cols, { key: "x", label: "X", cell: () => "x" }], rows, { empty: "" });
    const b = sortButton(t, 0);
    expect(b.tagName).toBe("BUTTON");
    expect(b.type).toBe("button");
    expect(header(t, 2).querySelector("button")).toBeNull();
    expect(header(t, 2).hasAttribute("aria-sort")).toBe(false);
    expect(header(t, 0).getAttribute("aria-sort")).toBe("none");
    b.click();
    expect(header(t, 0).getAttribute("aria-sort")).toBe("ascending");
    expect(header(t, 1).getAttribute("aria-sort")).toBe("none");
  });

  it("leaves rows that canClick rejects unclickable", () => {
    const seen: string[] = [];
    const t = sortableTable(cols, rows, { empty: "", onRowClick: (r) => seen.push(r.name), canClick: (r) => r.n !== null });
    const trs = [...t.querySelectorAll<HTMLElement>("tbody tr")];
    trs.forEach((tr) => tr.click());
    expect(seen).toEqual(["a", "c"]);
    expect(trs.map((tr) => tr.classList.contains("clickable"))).toEqual([true, false, true]);
  });

  it("opens a row with Enter or Space", () => {
    const seen: string[] = [];
    const t = sortableTable(cols, rows, { empty: "", onRowClick: (r) => seen.push(r.name) });
    const first = t.querySelector<HTMLElement>("tbody tr")!;
    expect(first.tabIndex).toBe(0);
    first.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    first.dispatchEvent(new KeyboardEvent("keydown", { key: " ", bubbles: true }));
    first.dispatchEvent(new KeyboardEvent("keydown", { key: "a", bubbles: true }));
    expect(seen).toEqual(["a", "a"]);
  });

  it("calls onRowClick with the row", () => {
    const seen: string[] = [];
    const t = sortableTable(cols, rows, { empty: "", onRowClick: (r) => seen.push(r.name) });
    (t.querySelectorAll("tbody tr")[0] as HTMLElement).click();
    expect(seen).toEqual(["a"]);
  });
});
