import { useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { menuApi } from "./menuApi";
import type { Draft, MenuApiKind } from "./menuApi";
import { useCan } from "./access";
import { CONFLICT_MESSAGE, RELOADING } from "./revisionErrors";

// Withdraws the item's open version, after a confirmation: the restaurant a draft or a
// returned version, the Menuly team any open one. `onDone` gets the message of what
// happened (the item is read again); `onConflict` is called when the item changed under
// the person.
export function WithdrawRevision({
  api,
  rid,
  draft,
  onDone,
  onConflict,
}: {
  api: MenuApiKind;
  rid: string;
  draft: Draft;
  onDone: (message: MessageKey) => void;
  onConflict: (message: MessageKey) => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const [asking, setAsking] = useState(false);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const allowed =
    can("draft") &&
    (api === "admin" || draft.state === "draft" || draft.state === "changes_requested");
  if (!allowed) return null;

  async function withdraw() {
    setBusy(true);
    setProblem(null);
    try {
      const result = await menuApi(client, api, rid).withdrawRevision(draft.revision_id);
      if (result.ok) {
        onDone("actions.done.withdrawn");
      } else if (result.status === 409) {
        const code = result.code ?? "";
        const message = CONFLICT_MESSAGE[code];
        // An answer that is not known is read as a change under the person: read it again.
        if (message === undefined || RELOADING.has(code)) {
          onConflict(message ?? "item.error.version_conflict");
        } else setProblem(message);
      } else {
        setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="menu-revision-actions" aria-label={t("actions.title")}>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {asking ? (
        <div className="shell-panel">
          <p>{t("actions.withdraw_warning")}</p>
          <div className="menu-actions">
            <button
              type="button"
              className="auth-primary"
              disabled={busy}
              onClick={() => void withdraw()}
            >
              {t("actions.confirm")}
            </button>
            <button type="button" className="auth-link-button" onClick={() => setAsking(false)}>
              {t("actions.cancel")}
            </button>
          </div>
        </div>
      ) : (
        <div className="menu-actions">
          <button type="button" className="auth-link-button" onClick={() => setAsking(true)}>
            {t("actions.withdraw")}
          </button>
        </div>
      )}
    </section>
  );
}
