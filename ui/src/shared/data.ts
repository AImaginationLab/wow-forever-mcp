// Readers for tool results, which arrive as unknown JSON.

export type Row = Record<string, unknown>;

export function isRecord(v: unknown): v is Row {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

export function num(v: unknown): number | null {
  return typeof v === "number" && Number.isFinite(v) ? v : null;
}

export function str(v: unknown): string {
  return typeof v === "string" ? v : "";
}

// The objects of an array; anything else is dropped.
export function records(v: unknown): Row[] {
  return Array.isArray(v) ? v.filter(isRecord) : [];
}

// The non-empty strings of an array; anything else is dropped.
export function strings(v: unknown): string[] {
  return Array.isArray(v) ? v.map(str).filter((s) => s !== "") : [];
}

export function formatCount(n: number): string {
  return n.toLocaleString();
}

export const capitalize = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1);

// "testy-mctestface" -> "Testy-Mctestface"
export function characterName(slug: string): string {
  return slug.split("-").map(capitalize).join("-");
}
