import { useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { TranslationLocale } from "@menuly/approvals";
import { isComplete, keyOf, stateOf } from "./rows";
import type { SheetRowData, TranslationText } from "./translationsApi";

export type RowAction = "save" | "check" | "approve" | "approve-own" | "discard" | "confirm";

export type RowAbilities = {
  menulyApproves: boolean;
  canApprove: boolean;
  canApproveOwn: boolean;
};

const FIELD_ERRORS: Record<string, MessageKey> = {
  wrong_script: "translation.error.wrong_script",
  text_invalid: "translation.error.text_invalid",
  text_too_long: "translation.error.text_too_long",
  not_in_source: "translation.error.not_in_source",
  name_required: "translation.error.required",
  description_required: "translation.error.required",
  portion_required: "translation.error.required",
  ingredients_count: "translation.error.ingredients_count",
};

const SUBJECT_LABEL: Record<SheetRowData["subject_type"], MessageKey> = {
  item: "translation.subject.item",
  category_name: "translation.subject.category_name",
  price_label_custom: "translation.subject.price_label_custom",
};

// One subject: the English beside its translation fields, its state and what can be done now.
export function SheetRow({
  row,
  locale,
  language,
  value,
  dirty,
  errors,
  busy,
  abilities,
  onChange,
  onAction,
}: {
  row: SheetRowData;
  locale: TranslationLocale;
  language: string;
  value: TranslationText;
  dirty: boolean;
  errors: Record<string, string>;
  busy: boolean;
  abilities: RowAbilities;
  onChange: (value: TranslationText) => void;
  onAction: (action: RowAction) => void;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const { source, open, live } = row;
  const state = stateOf(row);
  const id = `tr-${keyOf(row)}`;
  const locked = open?.state === "awaiting_approval";
  const editable = open !== null && (open.state === "draft" || open.state === "checked");
  const complete = isComplete(row);
  // Written for earlier English: it is saved again, changed or not, before a check or approval.
  const stale = open ? open.source_changed : state === "outdated";
  const ready = editable && complete && !dirty && !stale;
  const inputs = [
    "",
    "name",
    ...(source.description !== "" ? ["description"] : []),
    ...(source.portion !== "" ? ["portion"] : []),
    ...source.ingredients.map((_, i) => `ingredients[${i}]`),
  ];
  const unplaced = Object.keys(errors).some((name) => !inputs.includes(name));
  const { menulyApproves, canApprove, canApproveOwn } = abilities;

  // One input with its error; `english` is what stands beside it.
  function input(
    field: string,
    label: string,
    english: string,
    typed: string,
    set: (next: string) => void,
    long = false,
  ) {
    const code = errors[field];
    const message = code ? (FIELD_ERRORS[code] ?? "auth.error.generic") : undefined;
    const common = {
      id: `${id}-${field}`,
      lang: locale,
      value: typed,
      readOnly: locked,
      "aria-invalid": message ? true : undefined,
      "aria-describedby": message ? `${id}-${field}-error` : undefined,
    };
    return (
      <div className="translation-field" key={field}>
        <p lang="en" className="translation-english">
          {english}
        </p>
        <div className="auth-field">
          <label htmlFor={common.id}>{label}</label>
          {long ? (
            <textarea {...common} rows={3} onChange={(e) => set(e.target.value)} />
          ) : (
            <input {...common} onChange={(e) => set(e.target.value)} />
          )}
          {message ? (
            <p id={`${id}-${field}-error`} role="alert" className="auth-error">
              {t(message)}
            </p>
          ) : null}
        </div>
      </div>
    );
  }

  const action = (name: RowAction, label: MessageKey, disabled = false) => (
    <button
      type="button"
      className="auth-link-button"
      disabled={busy || disabled}
      onClick={() => onAction(name)}
    >
      {t(label)}
    </button>
  );

  return (
    <li className="review-list-item translation-row">
      <h2 lang="en">{source.name}</h2>
      <span className="auth-hint">{t(SUBJECT_LABEL[row.subject_type])}</span>
      <span className="menu-badge">{t(`translation.state.${state}`)}</span>
      {open?.source_changed || state === "outdated" ? (
        <span className="auth-hint">{t("translation.english_changed")}</span>
      ) : null}
      {open?.comment ? (
        <p className="shell-notice">
          {t("translation.comment")} {open.comment}
        </p>
      ) : null}
      {open && live ? (
        <p className="auth-hint">
          {t("translation.approved_now")} <span lang={locale}>{live.name}</span>
        </p>
      ) : null}
      {input("name", t("translation.field.name", { language }), source.name, value.name, (name) =>
        onChange({ ...value, name }),
      )}
      {source.description !== ""
        ? input(
            "description",
            t("translation.field.description", { language }),
            source.description,
            value.description,
            (description) => onChange({ ...value, description }),
            true,
          )
        : null}
      {source.portion !== ""
        ? input(
            "portion",
            t("translation.field.portion", { language }),
            source.portion,
            value.portion,
            (portion) => onChange({ ...value, portion }),
          )
        : null}
      {source.ingredients.map((word, i) =>
        input(
          `ingredients[${i}]`,
          t("translation.field.ingredient", { language, word }),
          word,
          value.ingredients[i] ?? "",
          (next) =>
            onChange({
              ...value,
              ingredients: value.ingredients.map((old, j) => (j === i ? next : old)),
            }),
        ),
      )}
      {errors[""] ? (
        <p role="alert" className="auth-error">
          {t(FIELD_ERRORS[errors[""]] ?? "auth.error.generic")}
        </p>
      ) : null}
      {unplaced ? (
        <p role="alert" className="auth-error">
          {t("translation.error.english_changed")}
        </p>
      ) : null}
      {asking ? (
        <div className="shell-confirm">
          <span>{t("translation.discard.confirm")}</span>
          <button
            type="button"
            className="auth-primary"
            disabled={busy}
            onClick={() => {
              setAsking(false);
              onAction("discard");
            }}
          >
            {t("translation.discard.yes")}
          </button>
          <button type="button" className="auth-link-button" onClick={() => setAsking(false)}>
            {t("translation.discard.keep")}
          </button>
        </div>
      ) : (
        <div className="translation-actions">
          {locked ? null : (
            <button
              type="button"
              className="auth-primary"
              disabled={busy || (!dirty && !stale)}
              onClick={() => onAction("save")}
            >
              {t("translation.save")}
            </button>
          )}
          {!menulyApproves && open?.state === "draft"
            ? action("check", "translation.check", !ready)
            : null}
          {menulyApproves && canApprove && editable
            ? action("approve", "translation.approve", !ready)
            : null}
          {!menulyApproves && canApproveOwn && editable && open.only_editor_is_me
            ? action("approve-own", "translation.approve_own", !ready)
            : null}
          {state === "outdated" && (!menulyApproves || canApprove)
            ? action("confirm", "translation.still_correct", dirty)
            : null}
          {open && !locked ? (
            <button
              type="button"
              className="auth-link-button"
              disabled={busy}
              onClick={() => setAsking(true)}
            >
              {t("translation.discard")}
            </button>
          ) : null}
        </div>
      )}
    </li>
  );
}
