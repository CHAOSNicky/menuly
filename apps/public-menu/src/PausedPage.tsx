import { say } from "@menuly/menu-render";
import type { Locale, Words } from "@menuly/menu-render";
import { useLayoutEffect } from "react";
import { useLanguage } from "./language";
import { LanguageSwitch } from "./LanguageSwitch";
import { Notice, useTitle } from "./Notice";
import { dropPlain } from "./plain";
import { strings } from "./strings";

export function PausedPage({
  name,
  locale,
  onLocale,
  languageFailed,
}: {
  name: Words;
  locale: Locale;
  onLocale: (locale: Locale) => void;
  languageFailed: boolean;
}) {
  const shown = say(name, locale);
  useTitle(shown.text);
  useLanguage(locale);
  useLayoutEffect(dropPlain, []);
  return (
    <Notice title={shown.text} lang={shown.lang}>
      <p>{strings[locale].paused}</p>
      <p>{strings[locale].askStaff}</p>
      {languageFailed ? <p role="alert">{strings[locale].languageFailed}</p> : null}
      <LanguageSwitch locale={locale} onLocale={onLocale} />
    </Notice>
  );
}
