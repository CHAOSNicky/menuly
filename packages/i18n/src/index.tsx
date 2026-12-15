import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { en } from "./en";
import { kn } from "./kn";

export type UILocale = "en" | "kn";
export type MessageKey = keyof typeof en;
export type Vars = Record<string, string>;

const dictionaries: Record<UILocale, Record<MessageKey, string>> = { en, kn };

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
  const [locale, setLocale] = useState<UILocale>(initial);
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
