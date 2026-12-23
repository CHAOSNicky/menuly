import { isUILocale } from "@menuly/i18n";
import type { MessageKey, UILocale } from "@menuly/i18n";

// Password length limits of the API (PasswordResetCompleteRequest, doc 03 §12).
const PASSWORD_MIN = 10;
const PASSWORD_MAX = 128;

export function passwordLengthOk(password: string): boolean {
  const length = [...password].length;
  return length >= PASSWORD_MIN && length <= PASSWORD_MAX;
}

// The language shown before login lives in this localStorage key (doc 03 §13).
const LOCALE_STORAGE_KEY = "menuly.ui_locale";
// Set when a person picks a language before signing in. Only then does the login
// send it: an account's language, remembered for the login screen, must not move
// to the next person's account on a shared browser.
const CHOSEN_STORAGE_KEY = "menuly.ui_locale_chosen";

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // Storage may be blocked; the language still applies for this visit.
  }
}

export function storedLocale(): UILocale | undefined {
  const value = read(LOCALE_STORAGE_KEY);
  return isUILocale(value) ? value : undefined;
}

export function storeLocale(locale: UILocale): void {
  write(LOCALE_STORAGE_KEY, locale);
}

export function markLocaleChosen(): void {
  write(CHOSEN_STORAGE_KEY, "1");
}

export function chosenLocale(): UILocale | undefined {
  return read(CHOSEN_STORAGE_KEY) === null ? undefined : storedLocale();
}

export function clearLocaleChosen(): void {
  write(CHOSEN_STORAGE_KEY, null);
}

// The message for a failed request that no screen words itself.
export function errorKey(status: number, code?: string): MessageKey {
  if (code === "busy") return "auth.error.busy";
  return status === 429 ? "auth.error.throttled" : "auth.error.generic";
}
