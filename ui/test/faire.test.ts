import { describe, expect, it } from "vitest";
import { renderFairePanel } from "../src/panels/faire/faire";
import { renderFaire } from "../src/shared/faire";
import faire from "./fixtures/wow_darkmoon_faire.json";

function mount(data: unknown): HTMLElement {
  const root = document.createElement("div");
  root.append(renderFaire(data));
  document.body.replaceChildren(root);
  return root;
}

const tables = (n: HTMLElement) => [...n.querySelectorAll("table")];
const headers = (t: Element) => [...t.querySelectorAll("thead th")].map((th) => th.textContent);
const body = (t: Element) => [...t.querySelectorAll<HTMLTableRowElement>("tbody tr")];
const money = (copper: number, text: string) => ({ copper, text });

describe("Faire panel", () => {
  it("shows the title, the house line and the plan", () => {
    const root = document.createElement("div");
    root.append(renderFairePanel(faire));
    expect(root.querySelector("h1")?.textContent).toBe("Darkmoon Faire");
    expect(root.querySelector(".panel-head")?.textContent).toContain("on House 116 (Blackwater · PvP)");
    expect(root.querySelectorAll("table")).toHaveLength(2);
    expect(root.querySelectorAll("tbody tr")).toHaveLength(15);
    expect(() => renderFairePanel("nope")).toThrow();
  });
});

describe("renderFaire", () => {
  it("shows the upcoming schedule with setup and the estimate label", () => {
    const n = mount(faire);
    const line = n.querySelector(".schedule");
    expect(line?.textContent).toContain("Opens Jan 4 in Elwynn Forest (setup Jan 1)");
    expect(n.querySelector(".schedule .badge")?.textContent).toBe("estimated (community schedule)");
  });

  it("shows an open Faire with its last day", () => {
    const data = structuredClone(faire);
    data.schedule.status = "open";
    data.schedule.location = "Mulgore";
    data.schedule.closes = "2027-01-10";
    expect(mount(data).querySelector(".schedule")?.textContent).toContain("Open now in Mulgore until Jan 10");
  });

  it("renders the deck table with 4 rows and the turn-in table with 11", () => {
    const n = mount(faire);
    const [decks, turnIns] = tables(n);
    expect(headers(decks!)).toEqual(["Deck", "Cards cost", "Deck after cut", "Net", "Verdict"]);
    expect(body(decks!)).toHaveLength(4);
    expect(body(decks!)[0]?.textContent).toContain("Beasts Deck");
    expect(body(decks!)[0]?.textContent).toContain("Can't build from the auction house: 8 card(s) not listed");
    expect(headers(turnIns!)).toEqual(["Item", "Qty", "Tickets", "Per ticket"]);
    expect(body(turnIns!)).toHaveLength(11);
  });

  it("shows missing money as a dash", () => {
    const n = mount(faire);
    const cells = [...body(tables(n)[0]!)[0]!.querySelectorAll("td")].map((td) => td.textContent);
    expect(cells.slice(1, 4)).toEqual(["—", "—", "—"]);
  });

  it("shows short_by, the rep requirement and notes under the item name", () => {
    const n = mount(faire);
    const first = body(tables(n)[1]!)[0]!;
    expect(first.querySelector("td")?.textContent).toContain("Torn Bear Pelt");
    expect(first.querySelector("td .small")?.textContent).toContain("Short by 5");
    expect(first.querySelector("td")?.textContent).toContain("only while Darkmoon Faire reputation is at most 1100");
    const data = structuredClone(faire) as { turn_ins: Record<string, unknown>[] };
    data.turn_ins[1]!.note = "bought 6 to fill 5";
    expect(body(tables(mount(data))[1]!)[1]?.textContent).toContain("bought 6 to fill 5");
  });

  it("sorts money by copper with missing values last", () => {
    const data = {
      schedule: faire.schedule,
      decks: [
        { name: "Alpha Deck", verdict: "Build", net: money(500, "5s 0c") },
        { name: "Beta Deck", verdict: "Unknown" },
        { name: "Gamma Deck", verdict: "Build", net: money(20000, "2g 0s 0c") },
        { name: "Delta Deck", verdict: "Build", net: money(-300, "-3s 0c") },
      ],
      turn_ins: [],
    };
    const n = mount(data);
    const th = [...n.querySelectorAll<HTMLElement>("thead th")].find((h) => h.textContent === "Net")!;
    const names = () => body(tables(n)[0]!).map((r) => r.querySelector("td")?.textContent);
    th.click();
    expect(names()).toEqual(["Delta Deck", "Alpha Deck", "Gamma Deck", "Beta Deck"]);
    th.click();
    expect(names()).toEqual(["Gamma Deck", "Alpha Deck", "Delta Deck", "Beta Deck"]);
    expect(body(tables(n)[0]!)[1]?.textContent).toContain("5s 0c");
  });

  it("shows notes as text at the bottom", () => {
    const n = mount({ ...faire, notes: ["first <b>note</b>"] });
    expect(n.querySelector("b")).toBeNull();
    const notes = [...n.querySelectorAll("p.note")].map((p) => p.textContent);
    expect(notes).toContain("first <b>note</b>");
    expect(n.querySelector(".faire")?.lastElementChild?.classList.contains("panel-foot")).toBe(true);
  });

  it("renders hostile names as text", () => {
    const hostile = "<img src=x onerror=alert(1)>";
    const data = structuredClone(faire);
    data.decks[0]!.name = hostile;
    data.turn_ins[0]!.name = hostile;
    const n = mount(data);
    expect(n.querySelector("img")).toBeNull();
    expect(n.textContent).toContain(hostile);
  });

  it("throws on something that is not an object", () => {
    expect(() => renderFaire(null)).toThrow();
  });
});
