// Rupee amounts (T7 Review Focus 5). The amount is read from text with an exact decimal
// rule, never through floating point, and anything that is not a plain number of rupees
// with at most two decimals is refused instead of guessed.

// The typing guard of the API: ₹10,00,000 in paise.
const MAX_AMOUNT_PAISE = 100_000_000;

export type RupeesResult = { paise: number } | { error: "invalid" | "zero" | "too_large" };

const PLAIN = /^(\d+)(?:\.(\d{1,2}))?$/;

export function parseRupees(input: string): RupeesResult {
  const match = PLAIN.exec(input.trim());
  if (match === null) return { error: "invalid" };
  const whole = (match[1] as string).replace(/^0+(?=\d)/, "");
  // Longer than the guard's own length: too large without any arithmetic.
  if (whole.length > 7) return { error: "too_large" };
  const paise = Number(whole) * 100 + Number((match[2] ?? "").padEnd(2, "0"));
  if (paise === 0) return { error: "zero" };
  if (paise > MAX_AMOUNT_PAISE) return { error: "too_large" };
  return { paise };
}

// The amount as the editing field shows it: "120" or "120.50".
export function toInputRupees(paise: number): string {
  const whole = Math.floor(paise / 100);
  const rest = paise % 100;
  return rest === 0 ? String(whole) : `${whole}.${String(rest).padStart(2, "0")}`;
}

// The amount as it is read on a screen, grouped the Indian way: ₹10,00,000.
export function formatRupees(paise: number): string {
  const whole = Math.floor(paise / 100);
  const rest = paise % 100;
  const grouped = whole.toLocaleString("en-IN");
  return rest === 0 ? `₹${grouped}` : `₹${grouped}.${String(rest).padStart(2, "0")}`;
}
