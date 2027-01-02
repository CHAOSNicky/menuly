import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { AllergenField } from "./AllergenField";
import type { AllergenValue } from "./AllergenField";
import type { DietaryClass } from "./menuApi";

const DIETARY: DietaryClass[] = ["veg", "non_veg", "egg"];

export interface DietValue {
  dietary: DietaryClass | "";
  jain: boolean;
  vegan: boolean;
  allergens: AllergenValue;
}

// A dish's diet and allergen fields (D-16), as the dish form and the restaurant's menu upload
// have them. Jain-friendly and Vegan exist only for a vegetarian dish.
export function DietFields({
  value,
  onChange,
  problem,
  allergenProblem,
}: {
  value: DietValue;
  onChange: (patch: Partial<DietValue>) => void;
  problem?: string | null;
  allergenProblem?: string | null;
}) {
  const t = useT();
  const id = useId();
  const veg = value.dietary === "veg";
  return (
    <>
      <div className="auth-field">
        <label htmlFor={id}>{t("item.dietary")}</label>
        <select
          id={id}
          value={value.dietary}
          onChange={(e) => {
            const dietary = e.target.value as DietValue["dietary"];
            onChange(dietary === "veg" ? { dietary } : { dietary, jain: false, vegan: false });
          }}
        >
          <option value="">{t("item.dietary.none")}</option>
          {DIETARY.map((d) => (
            <option key={d} value={d}>
              {t(`dietary.${d}` as MessageKey)}
            </option>
          ))}
        </select>
        <label className="menu-choice">
          <input
            type="checkbox"
            checked={value.jain}
            disabled={!veg}
            onChange={(e) => onChange({ jain: e.target.checked })}
          />
          {t("item.jain")}
        </label>
        <label className="menu-choice">
          <input
            type="checkbox"
            checked={value.vegan}
            disabled={!veg}
            onChange={(e) => onChange({ vegan: e.target.checked })}
          />
          {t("item.vegan")}
        </label>
        <p className="auth-hint">{t("item.dietary_hint")}</p>
        {problem ? <p className="auth-error auth-field-error">{problem}</p> : null}
      </div>
      <AllergenField
        value={value.allergens}
        onChange={(allergens) => onChange({ allergens })}
        error={allergenProblem ?? null}
      />
    </>
  );
}
