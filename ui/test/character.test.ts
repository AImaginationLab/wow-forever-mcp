import { describe, expect, it, vi } from "vitest";
import { renderCharacter } from "../src/panels/character/character";
import profile from "./fixtures/wow_get_character.json";
import equipment from "./fixtures/wow_get_character_equipment.json";
import professions from "./fixtures/wow_get_character_professions.json";
import house from "./fixtures/wow_find_auction_house.json";
import { failed, mount as place, ok, type Call } from "./helpers";

const byTool: Record<string, unknown> = {
  wow_get_character: profile,
  wow_get_character_equipment: equipment,
  wow_get_character_professions: professions,
  wow_find_auction_house: house,
};
const answering = () => vi.fn<Call>(async (name) => ok(byTool[name]));

const mount = (data: unknown, call: Call = answering()) => place(renderCharacter(data, { call }));

const tab = (n: HTMLElement, label: string) =>
  [...n.querySelectorAll<HTMLButtonElement>("[role=tab]")].find((t) => t.textContent === label)!;
const selected = (n: HTMLElement) => n.querySelector("[role=tab][aria-selected=true]")?.textContent;
const panel = (n: HTMLElement) => n.querySelector("[role=tabpanel]")!;

describe("renderCharacter: header", () => {
  it("opened with the profile: no call, name and level shown", () => {
    const call = answering();
    const n = mount(profile, call);
    expect(call).not.toHaveBeenCalled();
    expect(n.querySelector("h1")?.textContent).toBe("Testy Mctestface");
    expect(n.querySelector(".panel-head")?.textContent).toContain("Level 60 Gnome Mage");
    expect(n.querySelector(".panel-head")?.textContent).toContain("Alliance");
    expect(n.querySelector(".panel-head")?.textContent).toContain("The Unit Testers");
    expect(n.querySelector("[title='2025-12-20T10:00:00Z']")?.textContent).toMatch(/^Last login /);
    expect(["Gear", "Professions", "Auction house"].map((l) => tab(n, l)?.textContent)).toEqual(["Gear", "Professions", "Auction house"]);
  });

  it("keeps the left part of the line free of a trailing separator, with the last login apart", () => {
    const n = mount(profile);
    const parts = [...n.querySelectorAll(".panel-head .sub > *")];
    expect(parts.map((p) => p.textContent?.startsWith("Last login"))).toEqual([false, true]);
    expect(parts[0]?.textContent).toBe("Level 60 Gnome Mage · Alliance · <The Unit Testers>");
    expect(parts[1]?.getAttribute("title")).toBe("2025-12-20T10:00:00Z");
    const bare = mount({ ...profile, last_login: undefined, guild: "" });
    expect([...bare.querySelectorAll(".panel-head .sub > *")].map((p) => p.textContent)).toEqual(["Level 60 Gnome Mage · Alliance"]);
  });

  it("opened with equipment: one automatic wow_get_character call, Gear selected and filled", async () => {
    const call = answering();
    const n = mount(equipment, call);
    expect(call).toHaveBeenCalledTimes(1);
    expect(call).toHaveBeenCalledWith("wow_get_character", { character: "testy-mctestface" });
    expect(n.querySelector("h1")?.textContent).toBe("testy-mctestface");
    expect(selected(n)).toBe("Gear");
    expect(panel(n).querySelectorAll("tbody tr")).toHaveLength(3);
    await vi.waitFor(() => expect(n.querySelector("h1")?.textContent).toBe("Testy Mctestface"));
    expect(call).toHaveBeenCalledTimes(1);
  });

  it("renders a hostile guild as text", () => {
    const hostile = "<img src=x onerror=alert(1)>\x00<b>x</b>";
    const n = mount({ ...profile, guild: hostile });
    expect(n.querySelector("img")).toBeNull();
    expect(n.querySelector(".panel-head b")).toBeNull();
    expect(n.querySelector(".panel-head")?.textContent).toContain(hostile);
  });

  it("keeps the slug and shows the error when the automatic call fails, and the panel stays usable", async () => {
    const call = vi.fn<Call>(async (name) =>
      name === "wow_get_character" ? failed("no such character") : ok(byTool[name]),
    );
    const n = mount(equipment, call);
    await vi.waitFor(() => expect(n.querySelector(".panel-head .error")?.textContent).toBe("no such character"));
    expect(n.querySelector("h1")?.textContent).toBe("testy-mctestface");
    expect(panel(n).querySelectorAll("tbody tr")).toHaveLength(3);
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(panel(n).textContent).toContain("Tailoring"));
  });

  it("retries a failed header call on the next tab switch", async () => {
    const call = vi.fn<Call>(async (name) => ok(byTool[name]));
    call.mockRejectedValueOnce(new Error("offline"));
    const n = mount(equipment, call);
    await vi.waitFor(() => expect(n.querySelector(".panel-head .error")?.textContent).toBe("offline"));
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(n.querySelector("h1")?.textContent).toBe("Testy Mctestface"));
    expect(n.querySelector(".panel-head .error")).toBeNull();
  });
});

describe("renderCharacter: tabs", () => {
  it("shows gear with sentence-case slots, quality colours, notes", () => {
    const n = mount(equipment);
    const rows = [...panel(n).querySelectorAll("tbody tr")].map((r) => [...r.children].map((c) => c.textContent));
    expect(rows[0]).toEqual(["Head", "Placeholder Helm", "40"]);
    expect(rows[1]).toEqual(["Main hand", "Sample Sword of Testing", "60"]);
    expect(rows[2]?.[2]).toBe("—");
    expect(panel(n).querySelector(".q-rare")?.textContent).toBe("Placeholder Helm");
    expect(panel(n).querySelector(".q-epic")?.textContent).toBe("Sample Sword of Testing");
    expect(panel(n).querySelector("p.note")?.textContent).toContain("1 of 3 item level lookups failed");
  });

  it("clicking Professions twice calls its tool once and shows skill and recipe counts", async () => {
    const call = answering();
    const n = mount(profile, call);
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(panel(n).textContent).toContain("Tailoring"));
    tab(n, "Gear").click();
    tab(n, "Professions").click();
    expect(call.mock.calls.filter(([name]) => name === "wow_get_character_professions")).toHaveLength(1);
    expect(call).toHaveBeenCalledWith("wow_get_character_professions", { character: "testy-mctestface" });
    expect(selected(n)).toBe("Professions");
    const rows = [...panel(n).querySelectorAll("tbody tr")].map((r) => [...r.children].map((c) => c.textContent));
    expect(rows[0]).toEqual(["Tailoring", "300 / 300", "3"]);
    expect(rows[1]).toEqual(["Cooking", "75 / 150", "0"]);
  });

  it("never gives a skill bar a negative width", async () => {
    const odd = { ...professions, professions: [{ name: "Odd", skill_points: -5, max_skill_points: 100 }] };
    const n = mount(profile, vi.fn<Call>(async (name) => ok(name === "wow_get_character_professions" ? odd : byTool[name])));
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(panel(n).textContent).toContain("Odd"));
    expect(panel(n).querySelector<HTMLElement>(".skill .track > .bar")?.style.width).toBe("0%");
  });

  it("shows the error text when a tab result that loaded cannot be drawn", async () => {
    const huge = { ...equipment, notes: Array.from({ length: 200_000 }, () => "x") };
    const n = mount(profile, vi.fn<Call>(async (name) => ok(name === "wow_get_character_equipment" ? huge : byTool[name])));
    tab(n, "Gear").click();
    await vi.waitFor(() => expect(panel(n).querySelector(".error")).not.toBeNull());
    expect(panel(n).textContent).not.toContain("Loading");
  });

  it("puts the tables in boxes that scroll sideways", async () => {
    const n = mount(profile);
    tab(n, "Gear").click();
    await vi.waitFor(() => expect(panel(n).querySelector("table")).not.toBeNull());
    expect(panel(n).querySelector("table")?.parentElement?.classList.contains("table-scroll")).toBe(true);
  });

  it("draws the skill bar as a block element with the width of the skill", async () => {
    const n = mount(profile);
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(panel(n).textContent).toContain("Tailoring"));
    const bars = [...panel(n).querySelectorAll<HTMLElement>(".skill .track > .bar")];
    expect(bars.map((b) => b.tagName)).toEqual(["DIV", "DIV"]);
    expect(bars.map((b) => b.style.width)).toEqual(["100%", "50%"]);
    expect(panel(n).querySelector(".skill .track")?.tagName).toBe("DIV");
  });

  it("shows the house, its label, the neutral alternative, note and keep_it", async () => {
    const call = answering();
    const n = mount(profile, call);
    tab(n, "Auction house").click();
    expect(call).toHaveBeenCalledWith("wow_find_auction_house", { character: "testy-mctestface" });
    await vi.waitFor(() => expect(panel(n).textContent).toContain("Alliance Auction House"));
    const text = panel(n).textContent ?? "";
    expect(text).toContain("110");
    expect(text).toContain("Alliance · PvP");
    expect(text).toContain("Blackwater Auction House");
    expect(text).toContain("Blackwater · PvP");
    expect(text).toContain("WOW_DEFAULT_HOUSE=110 makes this the default house.");
    expect(text).toContain("unofficial community mapping");
  });

  it("opened with the house finder, lists candidates when nothing matched", () => {
    const n = mount({
      character: "testy-mctestface",
      candidates: [{ id: 5, name: "Some House", faction: "horde", unofficial_realm_type: "PvE" }],
      note: "No match.",
    });
    expect(selected(n)).toBe("Auction house");
    expect(panel(n).textContent).toContain("Some House");
    expect(panel(n).textContent).toContain("Horde · PvE");
    expect(panel(n).textContent).toContain("No match.");
  });

  it("shows a failed tab call as small text, does not cache it, and retries on the next open", async () => {
    const call = vi.fn<Call>(async (name) => ok(byTool[name]));
    call.mockResolvedValueOnce(failed("try later"));
    const n = mount(profile, call);
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(panel(n).querySelector(".error")?.textContent).toBe("try later"));
    tab(n, "Gear").click();
    tab(n, "Professions").click();
    await vi.waitFor(() => expect(panel(n).textContent).toContain("Tailoring"));
  });

  it("shows a rejected or synchronously throwing call as text", async () => {
    const rejected = mount(profile, vi.fn<Call>().mockRejectedValue(new Error("host said no")));
    tab(rejected, "Gear").click();
    await vi.waitFor(() => expect(panel(rejected).querySelector(".error")?.textContent).toBe("host said no"));
    const thrown = mount(profile, vi.fn<Call>(() => { throw new Error("not connected yet"); }));
    tab(thrown, "Gear").click();
    await vi.waitFor(() => expect(panel(thrown).querySelector(".error")?.textContent).toBe("not connected yet"));
  });

  it("rejects an unknown result", () => {
    expect(() => renderCharacter({ nothing: 1 }, { call: answering() })).toThrow();
  });
});
