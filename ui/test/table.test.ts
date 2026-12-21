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

describe("sortableTable", () => {
  it("shows the empty text with no rows", () => {
    const t = sortableTable(cols, [], { empty: "Nothing here" });
    expect(t.tagName).toBe("P");
    expect(t.textContent).toBe("Nothing here");
  });

  it("sorts ascending then descending, nulls last both ways", () => {
    const t = sortableTable(cols, rows, { empty: "" });
    header(t, 1).click();
    expect(names(t)).toEqual(["a", "c", "b"]);
    header(t, 1).click();
    expect(names(t)).toEqual(["c", "a", "b"]);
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
