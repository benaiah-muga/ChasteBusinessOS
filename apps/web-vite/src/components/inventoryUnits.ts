const INVARIANT_UNITS = new Set([
  "each", "ea", "pc", "pcs", "kg", "g", "mg", "ml", "l", "m", "cm", "mm", "km", "ft", "in", "oz", "lb",
]);

export function formatInventoryQuantity(thousandths: number, unit?: string): string {
  const quantity = thousandths / 1000;
  const value = quantity.toLocaleString("en", { maximumFractionDigits: 3 });
  return `${value} ${pluralizeUnit((unit ?? "").trim() || "unit", quantity)}`;
}

function pluralizeUnit(unit: string, quantity: number): string {
  if (new Intl.PluralRules("en").select(quantity) === "one") return unit;
  if (unit.endsWith("s") || INVARIANT_UNITS.has(unit.toLowerCase())) return unit;
  if (/(?:x|z|ch|sh)$/i.test(unit)) return `${unit}es`;
  if (/[^aeiou]y$/i.test(unit)) return `${unit.slice(0, -1)}ies`;
  return `${unit}s`;
}
