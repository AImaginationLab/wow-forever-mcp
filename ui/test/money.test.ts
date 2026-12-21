import { describe, expect, it } from "vitest";
import { formatMoney } from "../src/shared/money";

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
