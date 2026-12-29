import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { en } from "./en";
import { hi } from "./hi";
import { kn } from "./kn";
import { ta } from "./ta";

export type UILocale = "en" | "kn" | "hi" | "ta";
export const UI_LOCALES: readonly UILocale[] = ["en", "kn", "hi", "ta"];
// Each language's name in its own script, so a person finds theirs whatever is shown.
export const OWN_NAMES: Record<UILocale, string> = {
  en: "English",
  kn: "ಕನ್ನಡ",
  hi: "हिन्दी",
  ta: "தமிழ்",
};
export function isUILocale(value: unknown): value is UILocale {
  return (UI_LOCALES as readonly unknown[]).includes(value);
}
export type MessageKey = keyof typeof en;
export type Vars = Record<string, string>;

const dictionaries: Record<UILocale, Record<MessageKey, string>> = { en, kn, hi, ta };

interface LocaleState {
  locale: UILocale;
  setLocale: (locale: UILocale) => void;
}

const LocaleContext = createContext<LocaleState | null>(null);

export function LocaleProvider({
  locale: initial,
  children,
}: {
  locale: UILocale;
  children: ReactNode;
}) {
  const [chosen, setLocale] = useState<UILocale>(initial);
  // A value from storage or a server this build does not know shows English.
  const locale = isUILocale(chosen) ? chosen : "en";
  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);
  const value = useMemo(() => ({ locale, setLocale }), [locale]);
  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
}

function useLocaleState(): LocaleState {
  const state = useContext(LocaleContext);
  if (!state) throw new Error("LocaleProvider is missing");
  return state;
}

export function useLocale(): LocaleState {
  return useLocaleState();
}

export function useT(): (key: MessageKey, vars?: Vars) => string {
  const { locale } = useLocaleState();
  return useCallback(
    (key, vars) =>
      dictionaries[locale][key].replace(/\{(\w+)\}/g, (match, name: string) =>
        vars !== undefined && Object.hasOwn(vars, name) ? (vars[name] as string) : match,
      ),
    [locale],
  );
}

// A part of a page in another language: the kitchen screen speaks the kitchen's (D-128),
// while the document and the rest of the dashboard keep the login's.
export function LocaleScope({ locale, children }: { locale: string; children: ReactNode }) {
  const { setLocale } = useLocaleState();
  const chosen = isUILocale(locale) ? locale : "en";
  const value = useMemo(() => ({ locale: chosen, setLocale }), [chosen, setLocale]);
  return (
    <LocaleContext.Provider value={value}>
      <div lang={chosen}>{children}</div>
    </LocaleContext.Provider>
  );
}
