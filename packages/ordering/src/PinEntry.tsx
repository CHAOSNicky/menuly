import { useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { OrdersApi } from "./ordersApi";

// The PIN a waiter reads on the guest's phone, typed for that table.
export function PinEntry({
  api,
  tableId,
  label,
  onDone,
}: {
  api: OrdersApi;
  tableId: string;
  label: string;
  onDone: () => void;
}) {
  const t = useT();
  const id = useId();
  const [open, setOpen] = useState(false);
  const [pin, setPin] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const result = await api.enterPin(tableId, pin);
      if (result.ok) {
        setOpen(false);
        onDone();
      } else if (result.code === "pin_wrong") {
        setError(t("ordering.pin_wrong", { table: label, n: result.errors?.["tries_left"] ?? "" }));
      } else {
        setError(t(result.code === "pin_locked" ? "ordering.pin_locked" : "ordering.failed"));
      }
    } catch {
      setError(t("ordering.failed"));
    }
    setPin("");
    setBusy(false);
  };

  if (!open) {
    return (
      <button type="button" className="ordering-primary" onClick={() => setOpen(true)}>
        {t("ordering.enter_pin")}
      </button>
    );
  }
  return (
    <form className="ordering-pin" onSubmit={(e) => void submit(e)}>
      <label htmlFor={id}>{t("ordering.pin_label")}</label>
      <input
        id={id}
        value={pin}
        inputMode="numeric"
        pattern="[0-9]{4}"
        maxLength={4}
        autoComplete="off"
        autoFocus
        required
        onChange={(e) => setPin(e.target.value.replace(/\D/g, ""))}
      />
      <button type="submit" className="ordering-primary" disabled={busy}>
        {t("ordering.let_in")}
      </button>
      {error ? (
        <p role="alert" className="auth-error">
          {error}
        </p>
      ) : null}
    </form>
  );
}
