import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { fieldKey } from "./codes";
import { DietFields } from "./DietFields";
import { localesOf, textKey } from "./draft";
import type { Draft } from "./draft";
import type { ImportRow, ImportText, MenuLocale, TextEdit } from "./importApi";

const LABELS = ["half", "full", "regular", "large", "plate", "single", "double"] as const;
const MAX_PRICES = 6;

export type Problems = Record<string, string>;

type Props = {
  row: ImportRow;
  draft: Draft;
  ticked: string[];
  sections: { id: string; name: string }[];
  problems: Problems;
  busy: boolean;
  // The name field takes the focus: the person opened the row themselves.
  focus: boolean;
  // The restaurant types diet and allergens; the team does not (D-117).
  withDiet: boolean;
  onChange: (draft: Draft) => void;
  onAccept: () => void;
  onReject: () => void;
};

// The fields of one row, with what needs a close look said in words.
export function RowEditor(props: Props) {
  const { row, draft, ticked, problems, busy, onChange } = props;
  const t = useT();
  const id = useId();
  const language = (locale: MenuLocale) => t(`language.name.${locale}`);

  function textField(
    field: TextEdit["field"],
    position: number,
    locale: MenuLocale,
    label: string,
    focus = false,
  ) {
    const key = textKey(field, position, locale);
    const read: ImportText | undefined = row.texts.find(
      (x) => textKey(x.field, x.position, x.locale) === key,
    );
    const notes: MessageKey[] = [];
    if (read?.doubtful) notes.push("menuImport.doubtful");
    if (read?.origin === "ai_draft") notes.push("menuImport.ai_draft");
    if (read?.origin === "printed" && locale !== "en") notes.push("menuImport.check_letters");
    if (read && locale !== "en" && !ticked.includes(locale)) notes.push("menuImport.not_added");
    const errorCode =
      field === "price_label"
        ? (problems[`prices[${position}].label.${locale}`] ??
          (locale === "en" ? problems[`prices[${position}].label`] : undefined))
        : problems[`${field}.${locale}`];
    const noteId = `${id}-${key}`;
    const shared = {
      id: `${noteId}-input`,
      lang: locale,
      value: draft.texts[key] ?? "",
      "aria-describedby": notes.length > 0 || errorCode ? noteId : undefined,
      "aria-invalid": errorCode ? true : undefined,
    };
    const set = (value: string) => onChange({ ...draft, texts: { ...draft.texts, [key]: value } });
    return (
      <div className="auth-field" key={key}>
        <label htmlFor={shared.id}>{label}</label>
        {field === "description" ? (
          <textarea {...shared} rows={2} onChange={(e) => set(e.target.value)} />
        ) : (
          <input {...shared} autoFocus={focus} onChange={(e) => set(e.target.value)} />
        )}
        {notes.length > 0 || errorCode ? (
          <p id={noteId} className="import-note">
            {errorCode ? <strong className="auth-error">{t(fieldKey(errorCode))} </strong> : null}
            {notes.map((n) => t(n)).join(" ")}
          </p>
        ) : null}
      </div>
    );
  }

  const error = (field: string) =>
    problems[field] ? <p className="auth-error">{t(fieldKey(problems[field]))}</p> : null;

  const setPrice = (at: number, change: Partial<Draft["prices"][number]>) =>
    onChange({
      ...draft,
      prices: draft.prices.map((p, i) => (i === at ? { ...p, ...change } : p)),
    });

  // Removing a price moves the labels after it up with it.
  function removePrice(at: number) {
    const texts: Draft["texts"] = {};
    for (const [key, value] of Object.entries(draft.texts)) {
      const [field, position, locale] = key.split("|") as [TextEdit["field"], string, MenuLocale];
      const i = Number(position);
      if (field !== "price_label" || i < at) texts[key] = value;
      else if (i > at) texts[textKey(field, i - 1, locale)] = value;
    }
    onChange({ ...draft, texts, prices: draft.prices.filter((_, i) => i !== at) });
  }

  return (
    <form
      className="import-editor"
      aria-label={draft.texts[textKey("name", 0, "en")] || t("menuImport.no_name")}
      onSubmit={(event) => {
        event.preventDefault();
        props.onAccept();
      }}
    >
      {row.flags.length > 0 ? (
        <ul className="import-flags">
          {row.flags.map((flag) => (
            <li key={flag}>{t(`menuImport.flag.${flag}`)}</li>
          ))}
        </ul>
      ) : null}
      {row.double_of ? <p>{t("menuImport.double", { name: row.double_of.name })}</p> : null}
      {row.box === null && row.page !== null ? <p>{t("menuImport.not_on_page")}</p> : null}
      {localesOf(draft, ticked, "name", 0).map((l, i) =>
        textField(
          "name",
          0,
          l,
          t("menuImport.name", { language: language(l) }),
          props.focus && i === 0,
        ),
      )}
      {row.kind === "item" ? (
        <>
          {localesOf(draft, ticked, "description", 0).map((l) =>
            textField("description", 0, l, t("menuImport.description", { language: language(l) })),
          )}
          <div className="auth-field">
            <label htmlFor={`${id}-section`}>{t("menuImport.in_section")}</label>
            <select
              id={`${id}-section`}
              value={draft.category}
              onChange={(e) => onChange({ ...draft, category: e.target.value })}
            >
              <option value="">{t("menuImport.no_section")}</option>
              {props.sections.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
            {error("category_row_id")}
          </div>
          <fieldset>
            <legend>{t("menuImport.price_mode")}</legend>
            {row.price_printed ? (
              <p>{t("menuImport.printed", { price: row.price_printed })}</p>
            ) : null}
            {row.price_doubtful ? <p>{t("menuImport.price_doubtful")}</p> : null}
            {(["listed", "on_request"] as const).map((mode) => (
              <label key={mode} className="import-choice">
                <input
                  type="radio"
                  name={`${id}-mode`}
                  checked={draft.mode === mode}
                  onChange={() => onChange({ ...draft, mode })}
                />
                {t(`menuImport.${mode}`)}
              </label>
            ))}
            {draft.mode === "listed"
              ? draft.prices.map((price, i) => {
                  const n = String(i + 1);
                  return (
                    <div className="import-price" key={i}>
                      <div className="auth-field">
                        <label htmlFor={`${id}-amount-${i}`}>{t("menuImport.amount", { n })}</label>
                        <input
                          id={`${id}-amount-${i}`}
                          inputMode="decimal"
                          value={price.amount}
                          onChange={(e) => setPrice(i, { amount: e.target.value })}
                        />
                        {error(`prices[${i}].amount`)}
                      </div>
                      <div className="auth-field">
                        <label htmlFor={`${id}-label-${i}`}>{t("menuImport.label", { n })}</label>
                        <select
                          id={`${id}-label-${i}`}
                          value={price.code}
                          onChange={(e) => setPrice(i, { code: e.target.value })}
                        >
                          <option value="">{t("menuImport.own_label")}</option>
                          {LABELS.map((code) => (
                            <option key={code} value={code}>
                              {t(`label.${code}`)}
                            </option>
                          ))}
                        </select>
                      </div>
                      {price.code === ""
                        ? localesOf(draft, ticked, "price_label", i).map((l) =>
                            textField(
                              "price_label",
                              i,
                              l,
                              t("menuImport.label_in", { n, language: language(l) }),
                            ),
                          )
                        : error(`prices[${i}].label`)}
                      <button type="button" onClick={() => removePrice(i)}>
                        {t("menuImport.remove_price", { n })}
                      </button>
                    </div>
                  );
                })
              : null}
            {draft.mode === "listed" && draft.prices.length < MAX_PRICES ? (
              <button
                type="button"
                onClick={() =>
                  onChange({ ...draft, prices: [...draft.prices, { code: "", amount: "" }] })
                }
              >
                {t("menuImport.add_price")}
              </button>
            ) : null}
            {error("prices")}
            {error("price_mode")}
          </fieldset>
        </>
      ) : null}
      {props.withDiet && row.kind === "item" ? (
        <DietFields
          value={draft.diet}
          onChange={(diet) => onChange({ ...draft, diet })}
          problems={problems}
        />
      ) : null}
      <div className="import-tools">
        <button type="submit" disabled={busy}>
          {t("menuImport.accept")}
        </button>
        <button type="button" disabled={busy} onClick={props.onReject}>
          {t("menuImport.reject")}
        </button>
      </div>
    </form>
  );
}
