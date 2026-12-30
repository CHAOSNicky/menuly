import type { UILocale } from "@menuly/i18n";

const LOCALES: Record<UILocale, string> = { en: "en-IN", kn: "kn-IN", hi: "hi-IN", ta: "ta-IN" };

// A day of India as the API names it ("2027-01-05"), with its year: a date paid until may
// be more than a year ahead.
export function formatDay(day: string, locale: UILocale): string {
  return new Intl.DateTimeFormat(LOCALES[locale], {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(`${day}T00:00:00Z`));
}
