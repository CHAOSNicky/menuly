import { formatRupees } from "@menuly/approvals";
import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { PriceEntry } from "./menuApi";
import type { OfferErrors, OfferValues } from "./offers";

// The name of a price entry on a screen: its standard or custom label, otherwise its place.
export function useEntryLabel() {
  const t = useT();
  return (entry: PriceEntry, index: number): string =>
    entry.label_code
      ? t(`label.${entry.label_code}` as MessageKey)
      : (entry.label_custom ?? t("offers.entry", { n: String(index + 1) }));
}

// One optional offer price per price entry (D-20) and an optional start and end in India
// time. Hidden for an item priced on request. Display-only: guests cannot choose it.
export function OfferEditor({
  prices,
  value,
  errors,
  onChange,
}: {
  prices: PriceEntry[];
  value: OfferValues;
  errors: OfferErrors;
  onChange: (value: OfferValues) => void;
}) {
  const t = useT();
  const id = useId();
  const entryLabel = useEntryLabel();
  const error = (field: string) =>
    errors[field] ? (
      <p id={`${id}-${field}-error`} className="auth-error auth-field-error" role="alert">
        {t(errors[field])}
      </p>
    ) : null;
  const describedBy = (field: string) => (errors[field] ? `${id}-${field}-error` : undefined);

  return (
    <fieldset className="menu-prices menu-offers">
      <legend>{t("offers.title")}</legend>
      <p className="auth-hint">{t("offers.hint")}</p>
      {error("offers")}
      <ul className="menu-price-rows">
        {prices.map((price, i) => (
          <li key={price.id} className="menu-price-row">
            <div className="auth-field">
              <label htmlFor={`${id}-${price.id}`}>
                {t("offers.amount", { label: entryLabel(price, i) })}
              </label>
              <input
                id={`${id}-${price.id}`}
                type="text"
                inputMode="decimal"
                autoComplete="off"
                value={value.amounts[price.id] ?? ""}
                aria-invalid={errors[price.id] ? true : undefined}
                aria-describedby={describedBy(price.id)}
                onChange={(e) =>
                  onChange({ ...value, amounts: { ...value.amounts, [price.id]: e.target.value } })
                }
              />
              <p className="auth-hint">
                {t("offers.regular", { price: formatRupees(price.amount_paise) })}
              </p>
              {error(price.id)}
            </div>
          </li>
        ))}
      </ul>
      <div className="auth-field">
        <label htmlFor={`${id}-from`}>{t("offers.from")}</label>
        <input
          id={`${id}-from`}
          type="datetime-local"
          value={value.from}
          aria-invalid={errors["from"] ? true : undefined}
          aria-describedby={describedBy("from")}
          onChange={(e) => onChange({ ...value, from: e.target.value })}
        />
        {error("from")}
      </div>
      <div className="auth-field">
        <label htmlFor={`${id}-to`}>{t("offers.to")}</label>
        <input
          id={`${id}-to`}
          type="datetime-local"
          value={value.to}
          aria-invalid={errors["to"] ? true : undefined}
          aria-describedby={describedBy("to")}
          onChange={(e) => onChange({ ...value, to: e.target.value })}
        />
        {error("to")}
      </div>
    </fieldset>
  );
}
