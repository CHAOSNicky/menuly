import { useId, useState } from "react";
import { isUILocale, OWN_NAMES, UI_LOCALES, useLocale, useT } from "@menuly/i18n";
import type { UILocale } from "@menuly/i18n";
import { useAuth } from "./context";
import { markLocaleChosen, storeLocale } from "./strings";

// Chooses the dashboard language. The choice is kept in localStorage for the
// login page; a signed-in user also stores it on the account.
export function LanguageSwitch() {
  const t = useT();
  const id = useId();
  const { locale, setLocale } = useLocale();
  const { client, state } = useAuth();
  const [failed, setFailed] = useState(false);

  async function choose(next: UILocale) {
    setLocale(next);
    storeLocale(next);
    setFailed(false);
    // Signed in, the account takes it below; otherwise the next login sends it.
    if (state.status !== "signed_in") {
      markLocaleChosen();
      return;
    }
    try {
      const { response } = await client.PUT("/api/auth/me/ui-locale", {
        body: { ui_locale: next },
      });
      if (!response.ok) setFailed(true);
    } catch {
      setFailed(true);
    }
  }

  return (
    <div className="auth-language">
      <label htmlFor={id}>{t("language.label")}</label>
      <select
        id={id}
        value={locale}
        onChange={(event) => {
          if (isUILocale(event.target.value)) void choose(event.target.value);
        }}
      >
        {UI_LOCALES.map((l) => (
          <option key={l} value={l} lang={l}>
            {OWN_NAMES[l]}
          </option>
        ))}
      </select>
      {failed ? (
        <p role="alert" className="auth-error">
          {t("language.save_failed")}
        </p>
      ) : null}
    </div>
  );
}
