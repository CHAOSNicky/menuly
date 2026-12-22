import { useCallback, useState } from "react";
import { Field, useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { getReviewAssignees } from "../reviews/reviewsApi";
import { useLoad } from "../useLoad";

// Asks for the title and the assignee of a request of translations. `onSend` returns the message
// of a refusal, or null once the request is sent.
export function SendDialog({
  language,
  onSend,
  onClose,
}: {
  language: string;
  onSend: (title: string, assignee: string | null) => Promise<MessageKey | null>;
  onClose: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(() => getReviewAssignees(client), [client]);
  const { state } = useLoad(fetcher);
  const [title, setTitle] = useState(language);
  const [assignee, setAssignee] = useState("");
  const [error, setError] = useState<MessageKey | null>(null);
  const [titleError, setTitleError] = useState<MessageKey | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  async function send(event: { preventDefault(): void }) {
    event.preventDefault();
    const trimmed = title.trim();
    if (trimmed === "") return setTitleError("reviews.builder.error.title_required");
    if ([...trimmed].length > 100) return setTitleError("reviews.builder.error.title_invalid");
    setTitleError(undefined);
    setError(null);
    setBusy(true);
    const refused = await onSend(trimmed, assignee === "" ? null : assignee);
    if (refused !== null) {
      setError(refused);
      setBusy(false);
    }
  }

  return (
    <dialog open className="translation-dialog" aria-labelledby="send-title">
      <h2 id="send-title">{t("translation.send.title")}</h2>
      <form className="auth-form" onSubmit={(e) => void send(e)}>
        <Field
          label={t("reviews.builder.title_field")}
          value={title}
          onChange={setTitle}
          error={titleError ? t(titleError) : null}
        />
        <div className="auth-field">
          <label htmlFor="send-assignee">{t("admin.field.assignee")}</label>
          <select
            id="send-assignee"
            className="shell-select"
            value={assignee}
            onChange={(e) => setAssignee(e.target.value)}
          >
            <option value="">{t("admin.assignee.none")}</option>
            {state.status === "ready"
              ? state.data.assignees.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.full_name}
                  </option>
                ))
              : null}
          </select>
        </div>
        {error ? (
          <p role="alert" className="auth-error">
            {t(error)}
          </p>
        ) : null}
        <button type="submit" className="auth-primary" disabled={busy}>
          {t("translation.send.submit")}
        </button>
        <button type="button" className="auth-link-button" disabled={busy} onClick={onClose}>
          {t("translation.send.cancel")}
        </button>
      </form>
    </dialog>
  );
}
