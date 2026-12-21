import { isRecord, num, str } from "../../shared/data";
import { renderDepth } from "../../shared/depth";
import { el } from "../../shared/dom";
import { panelHeader } from "../../shared/header";
import { qualityClass } from "../../shared/quality";

// renderDepthPanel draws the Market depth panel for wow_market_depth.
// renderDepth also draws the notes.
export function renderDepthPanel(data: unknown): Node {
  if (!isRecord(data)) throw new Error("depth: not an object");
  const name = str(data.name) || `Item ${num(data.item_id) ?? "?"}`;
  const title = el("span", { class: qualityClass(str(data.quality)) }, name);
  return el("div", { class: "market" }, panelHeader(title, data), renderDepth(data));
}
