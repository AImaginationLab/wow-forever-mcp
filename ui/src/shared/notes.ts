import { el } from "./dom";

// A footer with a result's warning and notes, as text; null when there are none.
export function notesFooter(notes: string[], warning = ""): HTMLElement | null {
  const lines = notes.filter((n) => n !== "");
  if (!warning && lines.length === 0) return null;
  return el(
    "footer",
    { class: "panel-foot" },
    warning ? el("p", { class: "warning" }, warning) : null,
    ...lines.map((n) => el("p", { class: "note" }, n)),
  );
}
