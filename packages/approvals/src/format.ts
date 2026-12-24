import type { UILocale } from "@menuly/i18n";

// The amount as it is read on a screen, grouped the Indian way: ₹10,00,000.
export function formatRupees(paise: number): string {
  const whole = Math.floor(paise / 100);
  const rest = paise % 100;
  const grouped = whole.toLocaleString("en-IN");
  return rest === 0 ? `₹${grouped}` : `₹${grouped}.${String(rest).padStart(2, "0")}`;
}

const LOCALES: Record<UILocale, string> = { en: "en-IN", kn: "kn-IN", hi: "hi-IN", ta: "ta-IN" };

// A date ("31 Dec") or a date and time ("20 Dec 2026, 10:00") in India time (Asia/Kolkata).
export function formatIst(iso: string, locale: UILocale, withTime = false): string {
  const options: Intl.DateTimeFormatOptions = withTime
    ? {
        day: "numeric",
        month: "short",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      }
    : { day: "numeric", month: "short" };
  const parts = new Intl.DateTimeFormat(LOCALES[locale], {
    ...options,
    timeZone: "Asia/Kolkata",
  }).formatToParts(new Date(iso));
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? "";
  const day = `${get("day")} ${get("month")}`;
  return withTime ? `${day} ${get("year")}, ${get("hour")}:${get("minute")}` : day;
}
