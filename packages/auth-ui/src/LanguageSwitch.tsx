import { useState } from "react";
import { useLocale, useT } from "@menuly/i18n";
import { useAuth } from "./context";
import { markLocaleChosen, storeLocale } from "./strings";

// Switches the dashboard language. The choice is kept in localStorage for the
// login page; a signed-in user also stores it on the account.
export function LanguageSwitch() {
  const t = useT();
  const { locale, setLocale } = useLocale();
  const { client, state } = useAuth();
  const [failed, setFailed] = useState(false);
  const next = locale === "en" ? "kn" : "en";
  const name = t(`language.name.${next}`);

  async function switchLanguage() {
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
      <button
        type="button"
        className="auth-link-button"
        aria-label={t("language.switch_to", { language: name })}
        onClick={() => void switchLanguage()}
      >
        {name}
      </button>
      {failed ? (
        <p role="alert" className="auth-error">
          {t("language.save_failed")}
        </p>
      ) : null}
    </div>
  );
}
