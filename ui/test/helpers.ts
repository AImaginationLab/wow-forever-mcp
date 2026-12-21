import type { CallToolResult } from "@modelcontextprotocol/client";
import type { PanelContext } from "../src/shared/panel";

export type Call = PanelContext["call"];

// A successful result with structuredContent.
export const ok = (structuredContent: unknown): CallToolResult => ({
  content: [],
  structuredContent: structuredContent as Record<string, unknown>,
});

// A copy of a fixture whose property throws when read, so a renderer that reads it throws at once.
export function unreadable<T extends object>(value: T, key: string): T {
  return Object.defineProperty({ ...value }, key, {
    enumerable: true,
    get() {
      throw new Error("cannot draw");
    },
  });
}

// An isError result with one text block.
export const failed = (text: string): CallToolResult => ({ isError: true, content: [{ type: "text", text }] });

// Puts a rendered panel in the document and returns the element around it.
export function mount(node: Node): HTMLElement {
  const root = document.createElement("div");
  root.append(node);
  document.body.replaceChildren(root);
  return root;
}

export const headers = (n: Element) => [...n.querySelectorAll("thead th")].map((th) => th.textContent);
export const rows = (n: Element) => [...n.querySelectorAll<HTMLTableRowElement>("tbody tr:not(.drawer)")];
export const drawers = (n: Element) => [...n.querySelectorAll<HTMLTableRowElement>("tbody tr.drawer")];

// The sort button of the column with this label.
export const sortButton = (n: Element, label: string) =>
  [...n.querySelectorAll<HTMLButtonElement>("thead th button")].find((b) => b.textContent === label)!;
