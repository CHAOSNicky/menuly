// Dates in Asia/Kolkata. India has no daylight saving, so the offset is a fixed +05:30.
const IST_OFFSET_MS = 330 * 60_000;
const LOCAL = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/;

// The value of a `datetime-local` input read as India time, as RFC 3339 in UTC with
// seconds (`2026-12-20T05:00:00Z`); `null` for an empty or malformed value.
export function istToIso(local: string): string | null {
  const m = LOCAL.exec(local);
  if (m === null) return null;
  const [y, mo, d, h, mi] = m.slice(1).map(Number) as [number, number, number, number, number];
  const ms = Date.UTC(y, mo - 1, d, h, mi) - IST_OFFSET_MS;
  const date = new Date(ms);
  if (Number.isNaN(ms) || date.getUTCFullYear() < 1 || date.getUTCFullYear() > 9999) return null;
  return date.toISOString().replace(/\.\d{3}Z$/, "Z");
}

// An RFC 3339 instant as the value of a `datetime-local` input in India time; "" for none.
export function isoToIst(iso: string | null | undefined): string {
  if (!iso) return "";
  const ms = Date.parse(iso);
  if (Number.isNaN(ms)) return "";
  return new Date(ms + IST_OFFSET_MS).toISOString().slice(0, 16);
}
