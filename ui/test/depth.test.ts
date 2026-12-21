import { describe, expect, it } from "vitest";
import { renderDepth } from "../src/shared/depth";
import depth from "./fixtures/wow_market_depth.json";

const text = (n: Node) => n.textContent ?? "";

describe("renderDepth", () => {
  it("draws one bar per tier, as wide as its share of the largest tier", () => {
    const n = renderDepth(depth) as HTMLElement;
    const tiers = [...n.querySelectorAll(".tier")];
    expect(tiers).toHaveLength(2);
    const widths = [...n.querySelectorAll<HTMLElement>(".tier .bar")].map((b) => b.style.width);
    expect(widths[1]).toBe("100%");
    expect(parseFloat(widths[0] ?? "")).toBeCloseTo((3 / 97) * 100, 1);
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
});
