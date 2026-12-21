import { describe, expect, it, vi } from "vitest";
import { renderHolidays } from "../src/panels/holidays/holidays";
import holidays from "./fixtures/wow_holidays.json";
import faire from "./fixtures/wow_darkmoon_faire.json";

import { failed, mount as place, ok, type Call } from "./helpers";

const mount = (data: unknown, call: Call = vi.fn<Call>()) => place(renderHolidays(data, { call }));
const section = (n: HTMLElement, title: string) => [...n.querySelectorAll("section")].find((s) => s.querySelector("h2")?.textContent === title);
const events = (s: Element | undefined) => [...(s?.querySelectorAll(".event") ?? [])];
const planButtons = (n: HTMLElement) => [...n.querySelectorAll<HTMLButtonElement>("button")].filter((b) => b.textContent === "Faire plan");

describe("renderHolidays", () => {
  it("lists what is open under On now", () => {
    const n = mount(holidays);
    const open = events(section(n, "On now"));
    expect(open).toHaveLength(1);
    expect(open[0]?.textContent).toContain("Feast of Winter Veil");
    expect(open[0]?.textContent).toContain("13 days left");
    expect(open[0]?.textContent).toContain("Dec 15 – Jan 2");
    expect(open[0]?.querySelector(".badge")).toBeNull();
  });

  it("lists the rest under Coming up, with the Faire first", () => {
    const n = mount(holidays);
    const coming = events(section(n, "Coming up"));
    expect(coming).toHaveLength(5);
    expect(coming[0]?.textContent).toContain("Darkmoon Faire");
    expect(coming[0]?.textContent).toContain("in 14 days");
    expect(coming[0]?.textContent).toContain("Jan 4 – Jan 10");
    expect(coming[0]?.textContent).toContain("Elwynn Forest");
    expect(coming[0]?.textContent).toContain("setup Jan 1");
    expect(coming[0]?.querySelector(".badge")?.textContent).toBe("estimate");
  });

  it("uses singular day text, and puts a setting up Faire under Coming up", () => {
    const data = structuredClone(holidays) as { events: Record<string, unknown>[] };
    data.events[0]!.days_left = 1;
    data.events[1]!.status = "setting up";
    data.events[1]!.days_until_start = 1;
    const n = mount(data);
    expect(events(section(n, "On now"))[0]?.textContent).toContain("1 day left");
    expect(events(section(n, "Coming up"))[0]?.textContent).toContain("in 1 day");
    expect(events(section(n, "Coming up"))[0]?.textContent).not.toContain("1 days");
  });

  it("shows calendar dates the same in a time zone west of UTC", () => {
    const zone = process.env.TZ;
    process.env.TZ = "America/Los_Angeles";
    try {
      const n = mount(holidays);
      expect(events(section(n, "Coming up"))[0]?.textContent).toContain("setup Jan 1");
      expect(n.textContent).not.toContain("Dec 31");
    } finally {
      if (zone === undefined) delete process.env.TZ;
      else process.env.TZ = zone;
    }
  });

  it("says so when there are no events", () => {
    const n = mount({ ...holidays, events: [] });
    expect(n.textContent).toContain("Nothing on or coming up in this window");
    expect(n.querySelector("section")).toBeNull();
  });

  it("shows note and notes as text at the bottom", () => {
    const n = mount({ ...holidays, notes: ["extra <b>note</b>"] });
    expect(n.querySelector("b")).toBeNull();
    const notes = [...n.querySelectorAll("p.note")].map((p) => p.textContent);
    expect(notes).toEqual([holidays.note, "extra <b>note</b>"]);
  });

  it("renders a hostile name as text", () => {
    const hostile = "<img src=x onerror=alert(1)>";
    const data = structuredClone(holidays);
    data.events[0]!.name = hostile;
    const n = mount(data);
    expect(n.querySelector("img")).toBeNull();
    expect(n.textContent).toContain(hostile);
  });

  it("throws on something that is not a calendar", () => {
    expect(() => renderHolidays(null, { call: vi.fn<Call>() })).toThrow();
  });
});

describe("renderHolidays: Faire plan", () => {
  it("has one button, on the first Faire row only", () => {
    const n = mount(holidays);
    const faires = events(section(n, "Coming up")).filter((e) => e.textContent?.includes("Darkmoon Faire"));
    expect(faires).toHaveLength(3);
    expect(planButtons(n)).toHaveLength(1);
    expect(faires[0]?.querySelector("button")).not.toBeNull();
    expect(faires[1]?.querySelector("button")).toBeNull();
    expect(faires[2]?.querySelector("button")).toBeNull();
    expect(events(section(n, "Coming up"))[1]?.querySelector("button")).toBeNull();
  });

  it("picks the earliest Faire by start date, whatever the order", () => {
    const data = structuredClone(holidays);
    data.events.reverse();
    const n = mount(data);
    const row = planButtons(n)[0]!.closest(".event")!;
    expect(planButtons(n)).toHaveLength(1);
    expect(row.textContent).toContain("Jan 4 – Jan 10");
  });

  it("shows the choose-a-house text and no button without a house_id", () => {
    const { house_id: _house, ...noHouse } = holidays;
    const n = mount(noHouse);
    expect(planButtons(n)).toHaveLength(0);
    expect(n.textContent?.split("Choose your auction house in the chat to see the Faire plan.")).toHaveLength(2);
    const faires = events(section(n, "Coming up")).filter((e) => e.textContent?.includes("Darkmoon Faire"));
    expect(faires[0]?.textContent).toContain("Choose your auction house");
    expect(faires[1]?.textContent).not.toContain("Choose your auction house");
    expect(events(section(n, "On now"))[0]?.textContent).not.toContain("Choose your auction house");
  });

  it("calls wow_darkmoon_faire once and renders the plan under the row", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(faire));
    const n = mount(holidays, call);
    const button = planButtons(n)[0]!;
    button.click();
    expect(call).toHaveBeenCalledTimes(1);
    expect(call).toHaveBeenCalledWith("wow_darkmoon_faire", { house_id: 116, today: "2026-12-21" });
    expect(button.disabled).toBe(true);
    const row = events(section(n, "Coming up"))[0]!;
    await vi.waitFor(() => expect(row.querySelectorAll("table")).toHaveLength(2));
    expect(row.querySelectorAll("tbody tr")).toHaveLength(15);
    expect(button.disabled).toBe(false);
    button.click();
    button.click();
    expect(call).toHaveBeenCalledTimes(1);
    expect(row.querySelector("table")).not.toBeNull();
  });

  it("shows the error text, and keeps the button usable, when a plan that loaded cannot be drawn", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok({ ...faire, notes: Array.from({ length: 200_000 }, () => "x") }));
    const n = mount(holidays, call);
    const button = planButtons(n)[0]!;
    button.click();
    const row = events(section(n, "Coming up"))[0]!;
    await vi.waitFor(() => expect(row.querySelector(".error:not([hidden])")).not.toBeNull());
    expect(button.disabled).toBe(false);
    expect(row.querySelector(".plan")?.hasAttribute("hidden")).toBe(true);
    button.click();
    await vi.waitFor(() => expect(row.querySelector(".error:not([hidden])")).not.toBeNull());
    expect(call).toHaveBeenCalledTimes(1);
  });

  it("leaves today out of the call when the calendar has none", () => {
    const { today: _today, ...noToday } = holidays;
    const call = vi.fn<Call>().mockResolvedValue(ok(faire));
    const n = mount(noToday, call);
    planButtons(n)[0]!.click();
    expect(call).toHaveBeenCalledWith("wow_darkmoon_faire", { house_id: 116 });
    expect(Object.keys(call.mock.calls[0]![1])).toEqual(["house_id"]);
  });

  it("collapses and reopens the plan without another call", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(faire));
    const n = mount(holidays, call);
    const button = planButtons(n)[0]!;
    button.click();
    const plan = () => events(section(n, "Coming up"))[0]!.querySelector<HTMLElement>(".plan")!;
    await vi.waitFor(() => expect(plan().querySelector("table")).not.toBeNull());
    button.click();
    expect(plan().hidden).toBe(true);
    button.click();
    expect(plan().hidden).toBe(false);
    expect(call).toHaveBeenCalledTimes(1);
  });

  it("makes one call when the button is clicked twice at once", async () => {
    const call = vi.fn<Call>().mockResolvedValue(ok(faire));
    const n = mount(holidays, call);
    const [a] = planButtons(n);
    a!.click();
    a!.click();
    expect(call).toHaveBeenCalledTimes(1);
    await vi.waitFor(() => expect(n.querySelectorAll(".plan table")).toHaveLength(2));
  });

  it("shows the text of an isError result, and retries on the next click", async () => {
    const call = vi
      .fn<Call>()
      .mockResolvedValueOnce(failed("house 116 has no snapshot"))
      .mockResolvedValueOnce(ok(faire));
    const n = mount(holidays, call);
    const button = planButtons(n)[0]!;
    button.click();
    await vi.waitFor(() => expect(n.querySelector(".small.error")?.textContent).toBe("house 116 has no snapshot"));
    expect(button.disabled).toBe(false);
    button.click();
    expect(call).toHaveBeenCalledTimes(2);
    await vi.waitFor(() => expect(n.querySelectorAll(".plan table")).toHaveLength(2));
    expect(n.querySelector(".small.error")?.textContent).toBe("");
  });

  it("shows a rejected call, and retries", async () => {
    const call = vi.fn<Call>().mockRejectedValueOnce(new Error("host said no")).mockResolvedValueOnce(ok(faire));
    const n = mount(holidays, call);
    const button = planButtons(n)[0]!;
    button.click();
    await vi.waitFor(() => expect(n.querySelector(".small.error")?.textContent).toBe("host said no"));
    button.click();
    await vi.waitFor(() => expect(n.querySelectorAll(".plan table")).toHaveLength(2));
    expect(call).toHaveBeenCalledTimes(2);
  });

  it("shows a call that throws at once", async () => {
    const call = vi.fn<Call>(() => {
      throw new Error("not connected yet");
    });
    const n = mount(holidays, call);
    const button = planButtons(n)[0]!;
    button.click();
    await vi.waitFor(() => expect(n.querySelector(".small.error")?.textContent).toBe("not connected yet"));
    expect(button.disabled).toBe(false);
  });
});
