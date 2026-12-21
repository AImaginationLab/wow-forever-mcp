import { describe, expect, it } from "vitest";
import { el } from "../src/shared/dom";

describe("el", () => {
  it("renders strings as text, never markup", () => {
    const evil = "<img src=x onerror=alert(1)>";
    const td = el("td", {}, evil);
    expect(td.textContent).toBe(evil);
    expect(td.querySelector("img")).toBeNull();
  });

  it("sets class and title, and skips null children", () => {
    const d = el("div", { class: "a b", title: "t" }, null, "x", el("span", {}, "y"));
    expect(d.className).toBe("a b");
    expect(d.title).toBe("t");
    expect(d.textContent).toBe("xy");
  });
});
