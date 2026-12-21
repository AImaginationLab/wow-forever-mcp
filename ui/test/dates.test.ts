import { afterEach, describe, expect, it } from "vitest";
import { calendarDate, dateRange, dayCount } from "../src/shared/dates";

const zone = process.env.TZ;
afterEach(() => {
  if (zone === undefined) delete process.env.TZ;
  else process.env.TZ = zone;
});

describe("calendarDate", () => {
  it("formats a calendar date in short en-US form", () => {
    expect(calendarDate("2027-01-04")).toBe("Jan 4");
    expect(calendarDate("2026-12-15")).toBe("Dec 15");
  });

  it("does not shift the day for a viewer west of UTC", () => {
    process.env.TZ = "America/Los_Angeles";
    expect(new Date("2027-01-01").getDate()).toBe(31);
    expect(calendarDate("2027-01-01")).toBe("Jan 1");
  });

  it("does not shift the day for a viewer east of UTC", () => {
    process.env.TZ = "Pacific/Kiritimati";
    expect(calendarDate("2027-01-01")).toBe("Jan 1");
  });

  it("returns text that is not a calendar date as it is", () => {
    expect(calendarDate("soon")).toBe("soon");
    expect(calendarDate("")).toBe("");
  });
});

describe("dateRange and dayCount", () => {
  it("joins two dates, or shows one", () => {
    expect(dateRange("2026-12-15", "2027-01-02")).toBe("Dec 15 – Jan 2");
    expect(dateRange("2027-01-04", "2027-01-04")).toBe("Jan 4");
  });

  it("is singular for one day", () => {
    expect(dayCount(1)).toBe("1 day");
    expect(dayCount(13)).toBe("13 days");
    expect(dayCount(0)).toBe("0 days");
  });
});
