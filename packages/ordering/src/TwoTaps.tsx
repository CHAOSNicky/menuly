import { useState } from "react";
import { useT } from "@menuly/i18n";

// A button for something that cannot be undone: the first tap asks, the second does it.
export function TwoTaps({
  label,
  confirm,
  busy,
  onConfirm,
}: {
  label: string;
  confirm: string;
  busy: boolean;
  onConfirm: () => void;
}) {
  const t = useT();
  const [asked, setAsked] = useState(false);
  if (!asked) {
    return (
      <button type="button" onClick={() => setAsked(true)}>
        {label}
      </button>
    );
  }
  return (
    <span className="ordering-actions">
      <button
        type="button"
        className="ordering-primary"
        disabled={busy}
        onClick={() => {
          setAsked(false);
          onConfirm();
        }}
      >
        {confirm}
      </button>
      <button type="button" onClick={() => setAsked(false)}>
        {t("ordering.keep")}
      </button>
    </span>
  );
}
