import { describe, expect, it } from "vitest";
import { renderDepthPanel } from "../src/panels/depth/depth";
import { renderDepth } from "../src/shared/depth";
import depth from "./fixtures/wow_market_depth.json";
import { mount as place } from "./helpers";

const text = (n: Node) => n.textContent ?? "";

describe("renderDepth", () => {
  it("never gives a bar a negative width", () => {
    const n = renderDepth({ tiers: [{ unit_price: 100, quantity: -5, cumulative: 0 }, { unit_price: 200, quantity: 10, cumulative: 10 }] }) as HTMLElement;
    const widths = [...n.querySelectorAll<HTMLElement>(".tier .bar")].map((b) => b.style.width);
    expect(widths).toEqual(["0%", "100%"]);
  });

  it("draws one bar per tier, as wide as its share of the largest tier", () => {
    const n = renderDepth(depth) as HTMLElement;
    const tiers = [...n.querySelectorAll(".tier")];
    expect(tiers).toHaveLength(2);
    const widths = [...n.querySelectorAll<HTMLElement>(".tier .bar")].map((b) => b.style.width);
    expect(widths[1]).toBe("100%");
    expect(parseFloat(widths[0] ?? "")).toBeCloseTo((3 / 97) * 100, 1);
    expect(text(n.querySelector(".ladder-head")!)).toContain("Running total (units)");
    expect(text(tiers[0]!)).toContain("1g 0s 0c");
    expect(text(tiers[1]!)).toContain("100");
  });

  it("shows cheapest, market, the cost to buy and the list price", () => {
    const t = text(renderDepth(depth));
    expect(t).toContain("Cheapest 1g 0s 0c");
    expect(t).toContain("Market 5g 0s 0c");
    expect(t).toContain("Cost for 3: 3g 0s 0c");
    expect(t).toContain("List at 4g 99s 99c (you get 4g 74s 99c after the cut)");
  });

  it("leaves out what is missing", () => {
    const t = text(renderDepth({ ...depth, cost_to_buy: undefined, suggested_list_price: undefined }));
    expect(t).not.toContain("Cost for");
    expect(t).not.toContain("List at");
  });

  it("says when nothing is listed", () => {
    const t = text(renderDepth({ item_id: 4242, house_id: 116, tiers: [], listed_quantity: 0 }));
    expect(t).toContain("Not listed right now");
  });

  it("shows a cost note as text", () => {
    const d = structuredClone(depth) as Record<string, any>;
    d.cost_to_buy.note = "not enough listed: <i>the total</i> covers what is listed";
    const n = renderDepth(d) as HTMLElement;
    expect(n.querySelector("i")).toBeNull();
    expect(text(n)).toContain("<i>the total</i>");
  });

  it("shows notes as text, never as markup", () => {
    const n = renderDepth({ ...depth, notes: ["Prices are a snapshot.", "", "<b>x</b>"] }) as HTMLElement;
    const notes = [...n.querySelectorAll("p.note")].map((p) => p.textContent);
    expect(notes).toEqual(["Prices are a snapshot.", "<b>x</b>"]);
    expect(n.querySelector("b")).toBeNull();
    const foot = n.lastElementChild;
    expect(foot?.classList.contains("panel-foot")).toBe(true);
    expect(text(foot?.previousElementSibling ?? n)).toContain("List at");
  });
});

describe("renderDepthPanel", () => {
  const mount = (data: unknown) => place(renderDepthPanel(data));

  it("titles the panel with the item, the house and the snapshot time", () => {
    const n = mount(depth);
    expect(n.querySelector("h1")?.textContent).toBe("Bargain Ore");
    expect(n.textContent).toContain("on House 116 (Blackwater · PvP)");
    expect(n.querySelector(".snapshot")?.getAttribute("title")).toBe("2026-12-19T10:00:00Z");
  });

  it("draws one bar per tier, the largest at 100%", () => {
    const n = mount(depth);
    expect(n.querySelectorAll(".tier")).toHaveLength(2);
    const widths = [...n.querySelectorAll<HTMLElement>(".tier .bar")].map((b) => b.style.width);
    expect(widths[1]).toBe("100%");
  });

  it("shows Cost for only when cost_to_buy is present", () => {
    expect(mount(depth).textContent).toContain("Cost for 3: 3g 0s 0c");
    expect(mount({ ...depth, cost_to_buy: undefined }).textContent).not.toContain("Cost for");
  });

  it("says when nothing is listed", () => {
    expect(mount({ ...depth, tiers: [] }).textContent).toContain("Not listed right now");
  });

  it("colours the name only when there is a quality, in its own wrapper", () => {
    expect(mount(depth).querySelector("h1 .q-common")?.textContent).toBe("Bargain Ore");
    expect(mount({ ...depth, quality: "" }).querySelector("h1 span")).toBeNull();
    expect(mount(depth).firstElementChild?.className).toBe("depth-panel");
  });

  it("colours the name by quality and falls back to the item id", () => {
    expect(mount({ ...depth, quality: "epic" }).querySelector("h1 .q-epic")?.textContent).toBe("Bargain Ore");
    expect(mount({ ...depth, name: "" }).querySelector("h1")?.textContent).toBe("Item 1006");
  });

  it("shows each note once, as text", () => {
    const n = mount({ ...depth, notes: ["<b>x</b>"] });
    expect(n.querySelectorAll("p.note")).toHaveLength(1);
    expect(n.querySelector("b")).toBeNull();
    expect(n.textContent).toContain("<b>x</b>");
  });

  it("rejects a result that is not an object", () => {
    expect(() => renderDepthPanel(null)).toThrow();
  });
});
