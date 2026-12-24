// A name in the screen's language, else in English.
export function inLocale(names: Partial<Record<string, string>>, locale: string): string {
  return names[locale] ?? names["en"] ?? "";
}
