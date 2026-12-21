import { num, str, type Row } from "./data";
import { el } from "./dom";

// A panel's heading: the title, then "on House <id> (<label>)" and the snapshot time.
export function panelHeader(title: Node | string, data: Row): HTMLElement {
  const house = num(data.house_id);
  const label = str(data.house_label);
  const where = house === null ? "" : `on House ${house}` + (label ? ` (${label})` : "");
  const snapshot = str(data.snapshot_time);
  const when = snapshot ? new Date(snapshot) : null;
  const time =
    when && !Number.isNaN(when.getTime())
      ? el("span", { class: "snapshot", title: snapshot }, "Snapshot " + when.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" }))
      : null;
  return el("header", { class: "panel-head" }, el("h1", {}, title), el("p", { class: "sub" }, el("span", {}, where), time));
}
