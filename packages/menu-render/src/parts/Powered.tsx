import { MenulyMark } from "./icons";
import { t } from "../strings";
import type { Locale } from "../types";

// The last line of the menu: who it is powered by (D-38) and, on the diner's page, links
// to the privacy notice in their language and to Menuly's site.
export function Powered({ locale, siteUrl }: { locale: Locale; siteUrl: string | undefined }) {
  return (
    <p className="mr-powered">
      {siteUrl ? (
        <>
          <a href={`${siteUrl}/privacy/#${locale}`}>{t(locale, "privacy")}</a>
          <span aria-hidden="true">·</span>
        </>
      ) : null}
      <MenulyMark />
      {siteUrl ? <a href={`${siteUrl}/`}>{t(locale, "poweredBy")}</a> : t(locale, "poweredBy")}
    </p>
  );
}
