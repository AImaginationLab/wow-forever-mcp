import { describe, expect, it } from "vitest";
import { qualityClass } from "../src/shared/quality";

describe("qualityClass", () => {
  it("maps the known qualities, ignoring case", () => {
    expect(qualityClass("Epic")).toBe("q-epic");
    expect(qualityClass("poor")).toBe("q-poor");
  });

  it("returns nothing for other values, including inherited object keys", () => {
    for (const q of [undefined, "", "mythic", "constructor", "__proto__", "toString", "hasOwnProperty", "valueOf"]) {
      expect(qualityClass(q)).toBe("");
    }
  });
});
