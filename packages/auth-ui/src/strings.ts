import type { MessageKey } from "@menuly/i18n";

// Password length limits of the API (PasswordResetCompleteRequest, doc 03 §12).
const PASSWORD_MIN = 10;
const PASSWORD_MAX = 128;

export function passwordLengthOk(password: string): boolean {
  const length = [...password].length;
  return length >= PASSWORD_MIN && length <= PASSWORD_MAX;
}

// The language chosen before login lives in this localStorage key (doc 03 §13).
const LOCALE_STORAGE_KEY = "menuly.ui_locale";

function isUILocale(value: unknown): value is "en" | "kn" {
  return value === "en" || value === "kn";
}

export function storedLocale(): "en" | "kn" | undefined {
  try {
    const value = localStorage.getItem(LOCALE_STORAGE_KEY);
    return isUILocale(value) ? value : undefined;
  } catch {
    return undefined;
  }
}

export function storeLocale(locale: "en" | "kn"): void {
  try {
    localStorage.setItem(LOCALE_STORAGE_KEY, locale);
  } catch {
    // Storage may be blocked; the language still applies for this visit.
  }
}

// The message for a failed request that no screen words itself.
export function errorKey(status: number, code?: string): MessageKey {
  if (code === "busy") return "auth.error.busy";
  return status === 429 ? "auth.error.throttled" : "auth.error.generic";
}
