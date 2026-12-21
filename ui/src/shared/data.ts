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

export function formatCount(n: number): string {
  return n.toLocaleString();
}
