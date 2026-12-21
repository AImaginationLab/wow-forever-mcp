// Same output as Go wow.FormatMoney: leading zero units are dropped, the rest are kept.
export function formatMoney(copper: number): string {
  const sign = copper < 0 ? "-" : "";
  const n = Math.abs(Math.trunc(copper));
  const g = Math.floor(n / 10000);
  const s = Math.floor(n / 100) % 100;
  const c = n % 100;
  if (g > 0) return `${sign}${g}g ${s}s ${c}c`;
  if (s > 0) return `${sign}${s}s ${c}c`;
  return `${sign}${c}c`;
}

// The text of a server Money ({copper, text}), or null when there is none.
// The server's own text wins; formatMoney is the fallback.
export function moneyText(m: unknown): string | null {
  if (typeof m !== "object" || m === null) return null;
  const { copper, text } = m as { copper?: unknown; text?: unknown };
  if (typeof text === "string" && text !== "") return text;
  return typeof copper === "number" && Number.isFinite(copper) ? formatMoney(copper) : null;
}

// The copper of a server Money, for sorting, or null.
export function moneyCopper(m: unknown): number | null {
  if (typeof m !== "object" || m === null) return null;
  const { copper } = m as { copper?: unknown };
  return typeof copper === "number" && Number.isFinite(copper) ? copper : null;
}
