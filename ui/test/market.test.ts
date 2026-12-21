import { describe, expect, it, vi } from "vitest";
import { renderMarket } from "../src/panels/market/market";
import deals from "./fixtures/wow_find_deals.json";
import flips from "./fixtures/wow_vendor_flips.json";
import crafts from "./fixtures/wow_character_crafts.json";
import materials from "./fixtures/wow_profession_materials.json";
import depth from "./fixtures/wow_market_depth.json";
import { drawers, failed, headers, mount, ok, rows, type Call } from "./helpers";

const show = (data: unknown, call: Call = vi.fn<Call>()) => mount(renderMarket(data, { call }));

describe("renderMarket: deals", () => {
  it("renders one row per deal, with Profit in the header", () => {
    const n = show(deals);
    expect(rows(n)).toHaveLength(deals.deals.length);
    expect(headers(n)).toEqual(["Item", "Units", "Cost", "Profit", "Listed"]);
    expect(rows(n)[0]?.textContent).toContain("Bargain Ore");
    expect(rows(n)[0]?.textContent).toContain("11g 25s 0c");
  });

  it("shows the title, the house, the warning and the item quality", () => {
    const n = show(deals);
    expect(n.querySelector("h1")?.textContent).toBe("Deals");
    expect(n.textContent).toContain("on House 116 (Blackwater · PvP)");
    expect(n.textContent).toContain("Listings can be wrong or bait; check in game before buying.");
    expect(n.querySelector("tbody .q-uncommon")?.textContent).toBe("Reagent Dust");
    expect(n.querySelector(".snapshot")?.getAttribute("title")).toBe("2026-12-19T10:00:00Z");
    expect(n.querySelector(".snapshot")?.textContent).toMatch(/^Snapshot /);
  });

  it("says Nothing found right now when there are no deals", () => {
    const n = show({ deals: [] });
    expect(n.textContent).toContain("Nothing found right now");
    expect(n.querySelector("table")).toBeNull();
  });

  it("renders a hostile name as text", () => {
    const hostile = "<img src=x onerror=alert(1)>";
    const data = structuredClone(deals);
    data.deals[0]!.name = hostile;
    const n = show(data);
    expect(n.querySelector("img")).toBeNull();
    expect(rows(n)[0]?.textContent).toContain(hostile);
  });

  it("opens market depth under a clicked row with one call, and caches it", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(depth));
    const n = show(deals, call);
    const first = rows(n)[0]!;
    first.click();
    expect(call).toHaveBeenCalledTimes(1);
    expect(call).toHaveBeenCalledWith("wow_market_depth", { item_id: 1006, house_id: 116, quantity: 3 });
    expect(first.nextElementSibling?.classList.contains("drawer")).toBe(true);
    await vi.waitFor(() => expect(n.querySelectorAll(".drawer .tier")).toHaveLength(depth.tiers.length));

    first.click();
    expect(drawers(n)).toHaveLength(0);
    first.click();
    expect(call).toHaveBeenCalledTimes(1);
    expect(n.querySelectorAll(".drawer .tier")).toHaveLength(depth.tiers.length);
  });

  it("shows the text of an isError depth result in the drawer", async () => {
    const call = vi.fn<Call>().mockResolvedValue(failed("item 1006 is not listed"));
    const n = show(deals, call);
    rows(n)[0]!.click();
    await vi.waitFor(() => expect(drawers(n)[0]?.textContent).toBe("item 1006 is not listed"));
    expect(drawers(n)[0]?.querySelector(".error")).not.toBeNull();
  });

  it("shows the error text when a depth result that loaded cannot be drawn, and again on reopening", async () => {
    const huge = { ...depth, tiers: Array.from({ length: 200_000 }, () => ({ unit_price: 1, quantity: 1, cumulative: 1 })) };
    const call = vi.fn<Call>().mockResolvedValue(ok(huge));
    const n = show(deals, call);
    const first = rows(n)[0]!;
    first.click();
    await vi.waitFor(() => expect(drawers(n)[0]?.querySelector(".error")).not.toBeNull());
    expect(drawers(n)[0]?.textContent).not.toContain("Loading");
    first.click();
    first.click();
    expect(drawers(n)[0]?.querySelector(".error")).not.toBeNull();
  });

  it("does not keep an isError depth result: reopening the row calls again", async () => {
    const call = vi.fn<Call>().mockResolvedValueOnce(failed("try later")).mockResolvedValueOnce(ok(depth));
    const n = show(deals, call);
    const first = rows(n)[0]!;
    first.click();
    await vi.waitFor(() => expect(drawers(n)[0]?.textContent).toBe("try later"));
    first.click();
    first.click();
    expect(call).toHaveBeenCalledTimes(2);
    await vi.waitFor(() => expect(n.querySelectorAll(".drawer .tier")).toHaveLength(depth.tiers.length));
  });

  it("shows the message of a rejected call in the drawer, and retries on the next open", async () => {
    const call = vi.fn<Call>().mockRejectedValueOnce(new Error("host said no")).mockResolvedValueOnce(ok(depth));
    const n = show(deals, call);
    const first = rows(n)[0]!;
    first.click();
    await vi.waitFor(() => expect(drawers(n)[0]?.textContent).toBe("host said no"));
    first.click();
    first.click();
    expect(call).toHaveBeenCalledTimes(2);
    await vi.waitFor(() => expect(n.querySelectorAll(".drawer .tier")).toHaveLength(depth.tiers.length));
  });

  it("shows the message when the call throws at once", async () => {
    const call = vi.fn<Call>(() => {
      throw new Error("not connected yet");
    });
    const n = show(deals, call);
    rows(n)[0]!.click();
    await vi.waitFor(() => expect(drawers(n)[0]?.textContent).toBe("not connected yet"));
  });
});

describe("renderMarket: other layouts", () => {
  it("renders vendor flips", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(depth));
    const n = show(flips, call);
    expect(n.querySelector("h1")?.textContent).toBe("Vendor flips");
    expect(headers(n)).toEqual(["Item", "Vendor price", "Market", "Profit each", "Listed"]);
    expect(rows(n)).toHaveLength(flips.flips.length);
    rows(n)[0]!.click();
    expect(call).toHaveBeenCalledWith("wow_market_depth", { item_id: flips.flips[0]!.item_id, house_id: 116 });
  });

  it("renders crafts, linking each row to its product", () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(depth));
    const n = show(crafts, call);
    expect(n.querySelector("h1")?.textContent).toBe("Crafts for Testy-Mctestface");
    expect(headers(n)).toEqual(["Recipe", "Product", "Cost", "Profit", "Margin", "Listed"]);
    expect(rows(n)).toHaveLength(crafts.crafts.length);
    rows(n)[0]!.click();
    expect(call).toHaveBeenCalledWith("wow_market_depth", { item_id: 1003, house_id: 116 });
  });

  it("shows a craft's reason and note under its name, with the name as the title", () => {
    const n = show(crafts);
    const cell = rows(n)[2]!.querySelector("td")!;
    expect(cell.querySelector("[title]")?.getAttribute("title")).toBe("Mystery Brew");
    expect([...cell.querySelectorAll(".small")].map((s) => s.textContent)).toEqual([crafts.crafts[2]!.reason, crafts.crafts[2]!.note]);
  });

  it("opens no drawer for a craft without a product item", () => {
    const call = vi.fn<Call>();
    const data = structuredClone(crafts) as { crafts: Record<string, unknown>[] };
    delete data.crafts[0]!.product_item_id;
    const n = show(data, call);
    rows(n)[0]!.click();
    expect(call).not.toHaveBeenCalled();
    expect(drawers(n)).toHaveLength(0);
    expect(rows(n)[0]!.classList.contains("clickable")).toBe(false);
  });

  it("renders profession materials", () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(depth));
    const n = show(materials, call);
    expect(n.querySelector("h1")?.textContent).toBe("Materials for Testy-Mctestface");
    expect(headers(n)).toEqual(["Item", "Cheapest", "Market", "Listed", "Deal"]);
    expect(rows(n)).toHaveLength(materials.materials.length);
    expect(rows(n)[0]!.lastElementChild?.textContent).toBe("Yes (1)");
    rows(n)[1]!.click();
    expect(call).toHaveBeenCalledWith("wow_market_depth", { item_id: 1001, house_id: 116 });
  });

  it("shows notes as text", () => {
    const n = show({ ...flips, notes: ["first <b>note</b>", "second"] });
    expect(n.querySelector("b")).toBeNull();
    expect(n.textContent).toContain("first <b>note</b>");
    expect(n.textContent).toContain("second");
  });

  it("throws on a result it does not know", () => {
    expect(() => renderMarket({ items: [] }, { call: vi.fn<Call>() })).toThrow();
    expect(() => renderMarket(null, { call: vi.fn<Call>() })).toThrow();
  });
});
