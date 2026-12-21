import { NONE } from "./columns";
import { formatCount, isRecord, num, records, str, strings } from "./data";
import { el } from "./dom";
import { moneyText } from "./money";
import { notesFooter } from "./notes";

// The order book of one item (a wow_market_depth result): a bar per price
// tier, then cheapest and market, the cost to buy N, a list price and the
// notes.
export function renderDepth(depth: unknown): Node {
  const d = isRecord(depth) ? depth : {};
  const box = el("div", { class: "depth" });
  const tiers = records(d.tiers);

  if (tiers.length === 0) {
    box.append(el("p", { class: "empty" }, "Not listed right now."));
  } else {
    const most = Math.max(1, ...tiers.map((t) => num(t.quantity) ?? 0));
    const ladder = el(
      "div",
      { class: "ladder" },
      el("div", { class: "ladder-head" }, el("span", {}, "Price"), el("span", {}, ""), el("span", { class: "num" }, "Qty"), el("span", { class: "num" }, "Running total (units)")),
    );
    for (const t of tiers) {
      const qty = num(t.quantity) ?? 0;
      const bar = el("div", { class: "bar" });
      bar.style.width = `${Math.max(0, (qty / most) * 100)}%`;
      ladder.append(
        el(
          "div",
          { class: "tier" },
          el("span", { class: "num" }, moneyText(t.unit_price) ?? NONE),
          el("div", { class: "track" }, bar),
          el("span", { class: "num" }, "×" + formatCount(qty)),
          el("span", { class: "num" }, formatCount(num(t.cumulative) ?? 0)),
        ),
      );
    }
    box.append(ladder);
  }

  const facts: string[] = [];
  const cheapest = moneyText(d.cheapest_unit_price);
  const market = moneyText(d.market_unit_price);
  if (cheapest) facts.push("Cheapest " + cheapest);
  if (market) facts.push("Market " + market);
  const listed = num(d.listed_quantity);
  const auctions = num(d.auctions);
  if (listed !== null && listed > 0) {
    facts.push(formatCount(listed) + " listed" + (auctions !== null ? " in " + formatCount(auctions) + " auction" + (auctions === 1 ? "" : "s") : ""));
  }
  if (facts.length > 0) box.append(el("p", { class: "facts" }, facts.join(" · ")));

  if (isRecord(d.cost_to_buy)) {
    const b = d.cost_to_buy;
    const note = str(b.note);
    box.append(
      el("p", {}, `Cost for ${formatCount(num(b.quantity) ?? 0)}: ${moneyText(b.total) ?? NONE}`, note ? el("span", { class: "note" }, " (" + note + ")") : null),
    );
  }
  if (isRecord(d.suggested_list_price)) {
    const l = d.suggested_list_price;
    box.append(el("p", {}, `List at ${moneyText(l.unit_price) ?? NONE} (you get ${moneyText(l.net_after_cut) ?? NONE} after the cut)`));
  }
  const foot = notesFooter(strings(d.notes));
  if (foot) box.append(foot);
  return box;
}
