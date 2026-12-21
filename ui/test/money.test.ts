import { describe, expect, it } from "vitest";
import { formatMoney, moneyCopper, moneyText } from "../src/shared/money";

describe("formatMoney", () => {
  it.each([
    [10000, "1g 0s 0c"],
    [100, "1s 0c"],
    [123456789, "12345g 67s 89c"],
    [6271, "62s 71c"],
    [0, "0c"],
    [-150, "-1s 50c"],
    [12345, "1g 23s 45c"],
    [5, "5c"],
  ])("formats %i as %s", (copper, want) => {
    expect(formatMoney(copper)).toBe(want);
  });
});

describe("moneyText and moneyCopper", () => {
  it("prefers the server's text", () => {
    expect(moneyText({ copper: 10000, text: "1g 0s 0c" })).toBe("1g 0s 0c");
    expect(moneyText({ copper: 6271, text: "" })).toBe("62s 71c");
    expect(moneyText({ copper: 6271 })).toBe("62s 71c");
  });

  it("returns null for anything that is not money", () => {
    for (const v of [undefined, null, 5, "5c", {}, { copper: "5" }, { copper: Number.NaN }]) {
      expect(moneyText(v)).toBeNull();
      expect(moneyCopper(v)).toBeNull();
    }
  });

  it("reads the copper for sorting", () => {
    expect(moneyCopper({ copper: 42, text: "42c" })).toBe(42);
  });
});
