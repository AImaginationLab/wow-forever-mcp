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
