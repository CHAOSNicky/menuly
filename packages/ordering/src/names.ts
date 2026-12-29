// A name in the screen's language, else in English.
export function inLocale(names: Partial<Record<string, string>>, locale: string): string {
  return names[locale] ?? names["en"] ?? "";
}

// A dish of an order in the screen's language, with its price's label.
export function dishName(
  names: Partial<Record<string, { name: string; label?: string }>>,
  locale: string,
): string {
  const held = names[locale] ?? names["en"];
  return held?.label ? `${held.name} (${held.label})` : (held?.name ?? "");
}
