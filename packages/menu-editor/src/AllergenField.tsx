import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { ALLERGEN_CODES } from "./menuApi";
import type { AllergenCode, AllergenState } from "./menuApi";

export interface AllergenValue {
  state: AllergenState;
  codes: AllergenCode[];
}

const STATES: { state: AllergenState; label: MessageKey }[] = [
  { state: "contains", label: "allergen.state.contains" },
  { state: "none_confirmed", label: "allergen.state.none_confirmed" },
  { state: "not_provided", label: "allergen.state.not_provided" },
];

// The three allergen states (D-16). "Not provided" is its own state with its own words: it
// is never shown as "none" or as an empty list. The codes exist only with "Contains".
export function AllergenField({
  value,
  onChange,
  error,
}: {
  value: AllergenValue;
  onChange: (value: AllergenValue) => void;
  error?: string | null;
}) {
  const t = useT();
  const group = useId();
  return (
    <fieldset className="menu-allergens">
      <legend>{t("allergen.title")}</legend>
      <div className="menu-radios" role="radiogroup" aria-label={t("allergen.title")}>
        {STATES.map(({ state, label }) => (
          <label key={state} className="menu-choice">
            <input
              type="radio"
              name={`${group}-state`}
              checked={value.state === state}
              onChange={() => onChange({ state, codes: state === "contains" ? value.codes : [] })}
            />
            {t(label)}
          </label>
        ))}
      </div>
      {value.state === "contains" ? (
        <fieldset className="menu-allergen-codes">
          <legend>{t("allergen.codes")}</legend>
          {ALLERGEN_CODES.map((code) => (
            <label key={code} className="menu-choice">
              <input
                type="checkbox"
                checked={value.codes.includes(code)}
                onChange={(event) =>
                  onChange({
                    state: value.state,
                    codes: event.target.checked
                      ? ALLERGEN_CODES.filter((c) => c === code || value.codes.includes(c))
                      : value.codes.filter((c) => c !== code),
                  })
                }
              />
              {t(`allergen.${code}` as MessageKey)}
            </label>
          ))}
        </fieldset>
      ) : null}
      {error ? (
        <p className="auth-error auth-field-error" role="alert">
          {error}
        </p>
      ) : null}
    </fieldset>
  );
}
