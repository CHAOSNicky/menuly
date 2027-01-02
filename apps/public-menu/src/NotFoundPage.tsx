import { useLayoutEffect, useState } from "react";
import { urlLocale, useLanguage } from "./language";
import { LanguageSwitch } from "./LanguageSwitch";
import { Notice, useTitle } from "./Notice";
import { dropPlain } from "./plain";
import { strings } from "./strings";

export function NotFoundPage() {
  const [locale, setLocale] = useState(urlLocale);
  useTitle(strings[locale].notFound);
  useLanguage(locale);
  useLayoutEffect(dropPlain, []);
  return (
    <Notice title={strings[locale].notFound}>
      <LanguageSwitch locale={locale} onLocale={setLocale} />
    </Notice>
  );
}
