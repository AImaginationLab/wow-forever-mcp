import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const banned = /innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function/;
const src = resolve(__dirname, "..", "src");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? files(p) : [p];
  });
}

describe("ui/src", () => {
  it("never uses an unsafe HTML or code sink", () => {
    const all = files(src);
    expect(all.length).toBeGreaterThan(0);
    const bad = all.filter((f) => banned.test(readFileSync(f, "utf8")));
    expect(bad).toEqual([]);
  });
});
