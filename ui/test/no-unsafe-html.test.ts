import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

// Sinks that turn text into markup or code, or that open a connection. Names
// from data must never reach them, so ui/src uses none of them.
const banned = new RegExp(
  [
    "innerHTML", "outerHTML", "insertAdjacentHTML", String.raw`document\.write`,
    "createContextualFragment", "createElementNS", "DOMParser", "parseFromString", String.raw`\bsrcdoc\b`,
    String.raw`\bsetHTML(Unsafe)?\s*\(`, "parseHTMLUnsafe",
    String.raw`\beval\b`, String.raw`\bFunction\s*\(`, String.raw`\bset(Timeout|Interval)\s*\(`,
    String.raw`setAttribute(NS)?\((?!\s*["'\x60](aria-[a-z-]+|role|type|data-[a-z-]+)["'\x60])`,
    String.raw`\.(href|src|srcset|action|formAction|cssText)\s*=(?!=)`, "javascript:",
    String.raw`(?<!function )\bel\((?!\s*["'\x60])`,
    String.raw`(createElement(NS)?|\bel)\(\s*["'\x60](script|style|iframe|frame|object|embed|link|base|meta|a|img|form|svg)["'\x60]`,
    String.raw`\bimport\s*\(`, String.raw`\bfetch\s*\(`,
    "XMLHttpRequest|WebSocket|EventSource|sendBeacon|importScripts|RTCPeerConnection",
    String.raw`new\s+(Shared)?Worker`, String.raw`window\.open|\blocation\s*(=|\.(href|assign|replace))`,
  ].join("|"),
  "i",
);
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

  // Keeps the pattern from being weakened without a failing test.
  it("catches each sink", () => {
    const samples = [
      "n.innerHTML = s", "n.outerHTML = s", "n.insertAdjacentHTML('beforeend', s)", "document.write(s)", "document.writeln(s)",
      "range.createContextualFragment(s)", "new DOMParser()", "p.parseFromString(s, 'text/html')", "f.srcdoc = s",
      "n.setHTMLUnsafe(s)", "n.setHTML(s)", "Document.parseHTMLUnsafe(s)",
      "eval(s)", "(0, eval)(s)", "new Function(s)", "Function(s)", "setTimeout('x()', 1)", "setInterval(f, 1)",
      "n.setAttribute('onclick', s)", "n.setAttribute('href', s)", "n.setAttribute('style', s)", "n.setAttribute(name, s)",
      "n.setAttributeNS(ns, 'x', s)", "a.href = s", "i.src = s", "n.style.cssText = s", "x = 'javascript:alert(1)'",
      "el(tag, {})", "el('script', {}, s)", "el('style')", "el('iframe')", "el('a', {})", "el('img')", "el('form')",
      "document.createElement('script')", 'document.createElement("iframe")', "document.createElementNS(ns, 'svg')",
      "import('./x.js')", "fetch(u)", "new XMLHttpRequest()", "new WebSocket(u)", "new EventSource(u)",
      "navigator.sendBeacon(u)", "new Worker(u)", "new SharedWorker(u)", "importScripts(u)",
      "window.open(u)", "location = u", "location.href = u", "location.assign(u)", "location.replace(u)",
    ];
    const missed = samples.filter((s) => !banned.test(s));
    expect(missed).toEqual([]);
  });

  it("allows the plain calls the panels make", () => {
    const fine = [
      "el('div', { class: 'x' }, text)", "n.setAttribute('aria-selected', 'true')", "n.setAttribute('role', 'tab')",
      "b.setAttribute('type', 'button')", "th.setAttribute('data-key', k)", "export function el(tag: Tag)",
    ];
    expect(fine.filter((s) => banned.test(s))).toEqual([]);
  });
});
