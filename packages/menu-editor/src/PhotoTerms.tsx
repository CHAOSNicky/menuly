import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MenuApiKind } from "./menuApi";
import { CHECKLISTS, needsTick } from "./photoTerms";
import type { PhotoTermsErrors, PhotoTermsValue } from "./photoTerms";

const SOURCES = ["restaurant_original", "ai_generated"] as const;

// What a save of new photos needs: the restaurant's one tick, or the team's source,
// checklist and, after onboarding, that the restaurant confirmed its rights.
export function PhotoTerms({
  api,
  ended,
  value,
  onChange,
  count = 1,
  errors = {},
}: {
  api: MenuApiKind;
  // The restaurant's onboarding has ended.
  ended: boolean;
  value: PhotoTermsValue;
  onChange: (value: PhotoTermsValue) => void;
  // How many photos the save holds.
  count?: number;
  errors?: PhotoTermsErrors;
}) {
  const t = useT();
  const name = useId();
  const one = count === 1;
  const message = (error: PhotoTermsErrors[keyof PhotoTermsErrors]) =>
    error ? <p className="auth-error auth-field-error">{t(error)}</p> : null;
  const tick = needsTick(api, ended, value) ? (
    <div className="auth-field">
      <label className="menu-choice">
        <input
          type="checkbox"
          checked={value.confirmed}
          onChange={(e) => onChange({ ...value, confirmed: e.target.checked })}
        />
        {t(
          api === "restaurant"
            ? one
              ? "photo.tick_one"
              : "photo.tick_many"
            : one
              ? "photo.rights_one"
              : "photo.rights_many",
        )}
      </label>
      {message(errors.confirmed)}
    </div>
  ) : null;
  if (api === "restaurant") return tick;

  return (
    <>
      <fieldset className="menu-photo-terms">
        <legend>{t("photo.source")}</legend>
        {SOURCES.map((source) => (
          <label key={source} className="menu-choice">
            <input
              type="radio"
              name={name}
              checked={value.source === source}
              // The points and the tick belong to one source.
              onChange={() => onChange({ source, checklist: {}, confirmed: false })}
            />
            {t(`photo.source.${source}`)}
          </label>
        ))}
        {message(errors.source)}
      </fieldset>
      {value.source !== "" ? (
        <fieldset className="menu-photo-terms">
          <legend>{t("photo.checklist")}</legend>
          {CHECKLISTS[value.source].map((point) => (
            <label key={point} className="menu-choice">
              <input
                type="checkbox"
                checked={value.checklist[point] ?? false}
                onChange={(e) =>
                  onChange({
                    ...value,
                    checklist: { ...value.checklist, [point]: e.target.checked },
                  })
                }
              />
              {t(`photo.check.${point}`)}
            </label>
          ))}
          {message(errors.checklist)}
        </fieldset>
      ) : null}
      {tick}
    </>
  );
}
