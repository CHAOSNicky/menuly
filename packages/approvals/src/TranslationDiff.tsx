import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { TranslationLocale, TranslationText } from "./approvalsApi";

const FIELDS = [
  ["name", "review.field.name_en"],
  ["description", "review.field.description_en"],
  ["ingredients", "review.field.ingredients_en"],
  ["portion", "review.field.portion_en"],
] as const satisfies readonly (readonly [keyof TranslationText, MessageKey])[];

const lineOf = (text: TranslationText, field: keyof TranslationText) => {
  const value = text[field];
  return Array.isArray(value) ? value.join(", ") : value;
};

// A translation as the person who decides on it sees it: each field's English, the approved
// translation when there was one, and the proposed text.
export function TranslationDiff({
  source,
  live,
  proposed,
  locale,
}: {
  source: TranslationText;
  live: TranslationText | null;
  proposed: TranslationText;
  locale: TranslationLocale;
}) {
  const t = useT();
  const shown = FIELDS.filter(
    ([field]) => lineOf(source, field) !== "" || lineOf(proposed, field) !== "",
  );
  return (
    <div className="review-diff">
      <dl className="menu-content-view">
        {shown.map(([field, label]) => (
          <div key={field} className="review-diff-row">
            <dt>{t(label)}</dt>
            <dd>
              <span className="auth-hint">{t("review.translation.english")}: </span>
              <span className="review-value" lang="en">
                {lineOf(source, field)}
              </span>
            </dd>
            {live && lineOf(live, field) !== "" ? (
              <dd className="review-was">
                <span className="auth-hint">{t("translation.approved_now")}</span>
                <span className="review-value" lang={locale}>
                  {lineOf(live, field)}
                </span>
              </dd>
            ) : null}
            <dd>
              <span className="auth-hint">{t("review.proposed_value")}: </span>
              <span className="review-value" lang={locale}>
                {lineOf(proposed, field)}
              </span>
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
