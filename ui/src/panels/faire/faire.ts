import { isRecord } from "../../shared/data";
import { el } from "../../shared/dom";
import { renderFaire } from "../../shared/faire";
import { panelHeader } from "../../shared/header";

// renderFairePanel draws a wow_darkmoon_faire result: the house, then the plan.
export function renderFairePanel(data: unknown): Node {
  if (!isRecord(data)) throw new Error("faire: not an object");
  return el("div", {}, panelHeader("Darkmoon Faire", data), renderFaire(data));
}
