import { useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { CancelReason } from "./ordersApi";

const REASONS: CancelReason[] = ["sold_out", "ordered_by_mistake", "changed_mind", "other"];

// Cancelling a dish asks why, then asks again.
export function CancelDish({
  dish,
  busy,
  onCancel,
}: {
  dish: string;
  busy: boolean;
  onCancel: (code: CancelReason, reason: string) => void;
}) {
  const t = useT();
  const id = useId();
  const [open, setOpen] = useState(false);
  const [code, setCode] = useState<CancelReason | null>(null);
  const [reason, setReason] = useState("");

  if (!open) {
    return (
      <button
        type="button"
        aria-label={t("ordering.cancel_dish", { dish })}
        onClick={() => setOpen(true)}
      >
        {t("ordering.cancel")}
      </button>
    );
  }
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (code === null) return;
    setOpen(false);
    onCancel(code, reason);
  };
  return (
    <form className="ordering-cancel" onSubmit={submit}>
      <fieldset>
        <legend>{t("ordering.why", { dish })}</legend>
        {REASONS.map((r) => (
          <label key={r}>
            <input
              type="radio"
              name={id}
              required
              checked={code === r}
              onChange={() => setCode(r)}
            />
            {t(`ordering.reason.${r}`)}
          </label>
        ))}
        {code === "other" ? (
          <label className="ordering-reason">
            {t("ordering.reason_text")}
            <input
              value={reason}
              maxLength={200}
              required
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
        ) : null}
      </fieldset>
      <span className="ordering-actions">
        <button type="submit" className="ordering-primary" disabled={busy || code === null}>
          {t("ordering.cancel_this")}
        </button>
        <button type="button" onClick={() => setOpen(false)}>
          {t("ordering.keep")}
        </button>
      </span>
    </form>
  );
}
