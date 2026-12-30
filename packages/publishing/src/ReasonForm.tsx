import { useId, useState } from "react";
import type { FormEvent, Ref } from "react";
import { useT } from "@menuly/i18n";

// A reason only Menuly sees, then the change. What was typed stays after a refusal.
export function ReasonForm({
  submit,
  busy,
  onSubmit,
  onEdit,
  buttonRef,
}: {
  submit: string;
  busy: boolean;
  onSubmit: (reason: string) => void;
  onEdit?: () => void;
  buttonRef?: Ref<HTMLButtonElement>;
}) {
  const t = useT();
  const id = useId();
  const [reason, setReason] = useState("");
  return (
    <form
      className="publishing-form"
      noValidate
      onSubmit={(event: FormEvent) => {
        event.preventDefault();
        onSubmit(reason.trim());
      }}
    >
      <label className="auth-field" htmlFor={id}>
        {t("publishing.standing.reason")}
        <textarea
          id={id}
          rows={2}
          maxLength={500}
          value={reason}
          onChange={(event) => {
            setReason(event.target.value);
            onEdit?.();
          }}
        />
      </label>
      <button ref={buttonRef} type="submit" className="auth-primary" disabled={busy}>
        {submit}
      </button>
    </form>
  );
}
