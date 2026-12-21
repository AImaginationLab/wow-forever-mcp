const classes: Record<string, string> = {
  poor: "q-poor",
  common: "q-common",
  uncommon: "q-uncommon",
  rare: "q-rare",
  epic: "q-epic",
  legendary: "q-legendary",
};

export function qualityClass(q?: string): string {
  const key = q?.toLowerCase() ?? "";
  return Object.hasOwn(classes, key) ? classes[key]! : "";
}
