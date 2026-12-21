import { itemName } from "../../shared/columns";
import { isRecord, str } from "../../shared/data";
import { renderDepth } from "../../shared/depth";
import { el } from "../../shared/dom";
import { panelHeader } from "../../shared/header";
import { qualityClass } from "../../shared/quality";

// renderDepthPanel draws the Market depth panel for wow_market_depth.
// renderDepth also draws the notes.
export function renderDepthPanel(data: unknown): Node {
  if (!isRecord(data)) throw new Error("depth: not an object");
  const name = itemName(data);
  const quality = qualityClass(str(data.quality));
  const title = quality ? el("span", { class: quality }, name) : name;
  return el("div", { class: "depth-panel" }, panelHeader(title, data), renderDepth(data));
}
