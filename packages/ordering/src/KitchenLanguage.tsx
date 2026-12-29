import type { FormEvent } from "react";
import { OWN_NAMES, UI_LOCALES, useT } from "@menuly/i18n";
import type { Settings } from "./tablesApi";

// The language of the kitchen screen, apart from anyone's own (D-128). Each is named in its
// own script, so that whoever reads only that one finds it.
export function KitchenLanguage({
  chosen,
  onChoose,
  onSubmit,
  disabled,
}: {
  chosen: Settings["kitchen_locale"];
  onChoose: (locale: Settings["kitchen_locale"]) => void;
  onSubmit: (event: FormEvent) => void;
  disabled: boolean;
}) {
  const t = useT();
  return (
    <form onSubmit={onSubmit}>
      <fieldset className="ordering-take" disabled={disabled}>
        <fieldset className="ordering-choices">
          <legend>{t("tables.kitchen_language")}</legend>
          {UI_LOCALES.map((locale) => (
            <label key={locale} lang={locale}>
              <input
                type="radio"
                name="kitchen_locale"
                checked={chosen === locale}
                onChange={() => onChoose(locale)}
              />
              {OWN_NAMES[locale]}
            </label>
          ))}
        </fieldset>
        <button type="submit" className="ordering-primary">
          {t("tables.save_kitchen_language")}
        </button>
      </fieldset>
    </form>
  );
}
