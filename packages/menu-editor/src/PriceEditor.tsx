import { useId, useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import type { Outcome } from "@menuly/dashboard-shell";
import { PRICE_LABELS } from "./menuApi";
import type { Menu, PriceEntry, PriceLabelCode, PriceUpdateEntry } from "./menuApi";
import { savedKey } from "./savedKey";
import {
  blankRow,
  buildPrices,
  MAX_CUSTOM_LABEL,
  MAX_PRICES,
  pricesErrorsFrom,
  rowsFrom,
} from "./priceRows";
import type { PriceErrors, PriceMode, PriceRow } from "./priceRows";

export interface PriceValue {
  priceMode: PriceMode;
  prices: PriceEntry[];
}

// The fields of the price editor, controlled by the caller: used on their own by the new
// item form and inside PriceEditor.
export function PriceFields({
  mode,
  rows,
  errors,
  onMode,
  onRows,
}: {
  mode: PriceMode;
  rows: PriceRow[];
  errors: PriceErrors;
  onMode: (mode: PriceMode) => void;
  onRows: (rows: PriceRow[]) => void;
}) {
  const t = useT();
  const group = useId();
  const change = (i: number, patch: Partial<PriceRow>) =>
    onRows(rows.map((row, j) => (j === i ? { ...row, ...patch } : row)));
  const error = (field: string) =>
    errors[field] ? (
      <p className="auth-error auth-field-error" role="alert">
        {t(errors[field])}
      </p>
    ) : null;

  return (
    <fieldset className="menu-prices">
      <legend>{t("prices.title")}</legend>
      <div className="menu-radios" role="radiogroup" aria-label={t("prices.mode")}>
        {(["listed", "on_request"] as const).map((value) => (
          <label key={value} className="menu-choice">
            <input
              type="radio"
              name={`${group}-mode`}
              checked={mode === value}
              onChange={() => onMode(value)}
            />
            {t(value === "listed" ? "prices.mode.listed" : "prices.mode.on_request")}
          </label>
        ))}
      </div>
      {mode === "on_request" ? (
        <p className="auth-hint">{t("prices.on_request_note")}</p>
      ) : (
        <>
          {error("prices")}
          <ul className="menu-price-rows">
            {rows.map((row, i) => (
              <li key={row.key} className="menu-price-row">
                <div className="menu-price-line">
                  <select
                    aria-label={t("prices.label", { n: String(i + 1) })}
                    value={row.choice}
                    onChange={(event) =>
                      change(i, { choice: event.target.value as PriceRow["choice"] })
                    }
                  >
                    <option value="">{t("prices.label.none")}</option>
                    {PRICE_LABELS.map((code: PriceLabelCode) => (
                      <option key={code} value={code}>
                        {t(`label.${code}` as MessageKey)}
                      </option>
                    ))}
                    <option value="custom">{t("prices.label.custom")}</option>
                  </select>
                  {row.choice === "custom" ? (
                    <input
                      type="text"
                      aria-label={t("prices.custom", { n: String(i + 1) })}
                      value={row.custom}
                      maxLength={MAX_CUSTOM_LABEL * 2}
                      onChange={(event) => change(i, { custom: event.target.value })}
                    />
                  ) : null}
                  <input
                    type="text"
                    inputMode="decimal"
                    autoComplete="off"
                    aria-label={t("prices.amount", { n: String(i + 1) })}
                    aria-invalid={errors[`prices[${i}].amount`] ? true : undefined}
                    value={row.amount}
                    onChange={(event) => change(i, { amount: event.target.value })}
                  />
                  {rows.length > 1 ? (
                    <button
                      type="button"
                      className="auth-link-button"
                      onClick={() => onRows(rows.filter((_, j) => j !== i))}
                    >
                      {t("prices.remove", { n: String(i + 1) })}
                    </button>
                  ) : null}
                </div>
                {error(`prices[${i}].label`)}
                {error(`prices[${i}].amount`)}
              </li>
            ))}
          </ul>
          {rows.length < MAX_PRICES ? (
            <button
              type="button"
              className="auth-link-button"
              onClick={() => onRows([...rows, blankRow()])}
            >
              {t("prices.add")}
            </button>
          ) : (
            <p className="auth-hint">{t("prices.max")}</p>
          )}
        </>
      )}
    </fieldset>
  );
}

// An item's prices, saved on their own (a fast-update field, D-44). `onSave` sends the
// prices with the version of the item; on a 409 `onConflict` asks the caller to reload
// the row, and the new `value` replaces what was typed.
export function PriceEditor({
  value,
  dish,
  liveState,
  onSave,
  onConflict,
}: {
  value: PriceValue;
  dish: string;
  /** Where the live menu stands, for what is said after a save. */
  liveState: Menu["live_state"];
  onSave: (body: {
    price_mode: PriceMode;
    prices: PriceUpdateEntry[];
  }) => Promise<Outcome<{ offers_off: string[]; offers_gone: string[] }>>;
  onConflict?: () => void;
}) {
  const t = useT();
  const [mode, setMode] = useState<PriceMode>(value.priceMode);
  const [rows, setRows] = useState<PriceRow[]>(() => rowsFrom(value.prices));
  const [errors, setErrors] = useState<PriceErrors>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [saved, setSaved] = useState<{ offerHidden: boolean; offerGone: boolean } | null>(null);
  const [busy, setBusy] = useState(false);

  // A new `value` (a save answered, or the row was read again) replaces what was typed, in
  // the same render: an edit is never built on the old rows and their entry IDs.
  const [shown, setShown] = useState(value);
  if (shown !== value) {
    setShown(value);
    setMode(value.priceMode);
    setRows(rowsFrom(value.prices));
  }

  async function submit() {
    setSaved(null);
    setProblem(null);
    const built = buildPrices(mode, rows);
    if ("errors" in built) {
      setErrors(built.errors);
      return;
    }
    setErrors({});
    setBusy(true);
    try {
      const result = await onSave(built.body);
      if (result.ok) {
        setSaved({
          offerHidden: (result.data?.offers_off.length ?? 0) > 0,
          offerGone: (result.data?.offers_gone.length ?? 0) > 0,
        });
      } else if (result.status === 422 && result.errors) setErrors(pricesErrorsFrom(result.errors));
      else if (result.status === 409) {
        setProblem("prices.error.version_conflict");
        onConflict?.();
      } else setProblem(result.status === 403 ? "prices.error.forbidden" : "auth.error.generic");
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="menu-price-editor">
      <PriceFields mode={mode} rows={rows} errors={errors} onMode={setMode} onRows={setRows} />
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {saved ? (
        <div role="status" className="shell-ok">
          <p>{t(savedKey(liveState, "prices.saved"))}</p>
          {saved.offerHidden ? <p>{t("save.offer_hidden", { dish })}</p> : null}
          {saved.offerGone ? <p>{t("save.offer_removed", { dish })}</p> : null}
        </div>
      ) : null}
      <button type="button" className="auth-primary" disabled={busy} onClick={() => void submit()}>
        {t("prices.save")}
      </button>
    </div>
  );
}
