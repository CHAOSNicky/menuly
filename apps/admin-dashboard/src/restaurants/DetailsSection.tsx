import { useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { FormError, useAuth } from "@menuly/auth-ui";
import { KINDS, listAssignees, patchRestaurant } from "../adminApi";
import type { Assignee, RestaurantDetail, RestaurantKind } from "../adminApi";
import { useCallback } from "react";
import { useLoad } from "@menuly/dashboard-shell";

// Status, access, kind and assignee. The display name is governed (D-105): shown here,
// never edited; its change comes with the branding approval in T10.
export function DetailsSection({
  restaurant,
  canEdit,
  onChanged,
}: {
  restaurant: RestaurantDetail;
  canEdit: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [kind, setKind] = useState<RestaurantKind>(restaurant.kind);
  const [assignee, setAssignee] = useState(restaurant.assigned_to ?? "");
  // A new version (after a save or a conflict) resets the form to the
  // restaurant as it is now, so a stale value is never sent as an edit.
  const [formVersion, setFormVersion] = useState(restaurant.version);
  if (formVersion !== restaurant.version) {
    setFormVersion(restaurant.version);
    setKind(restaurant.kind);
    setAssignee(restaurant.assigned_to ?? "");
  }
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  const kindId = useId();
  const assigneeId = useId();
  const fetcher = useCallback(() => listAssignees(client), [client]);
  const { state } = useLoad(fetcher);
  const assignees: Assignee[] = state.status === "ready" ? state.data.assignees : [];

  const kindChanged = kind !== restaurant.kind;
  const assigneeChanged = assignee !== (restaurant.assigned_to ?? "");

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!kindChanged && !assigneeChanged) return;
    setBusy(true);
    setProblem(null);
    setDone(false);
    try {
      const result = await patchRestaurant(client, restaurant.id, {
        version: restaurant.version,
        ...(kindChanged ? { kind } : {}),
        ...(assigneeChanged ? { assigned_to: assignee === "" ? null : assignee } : {}),
      });
      if (result.ok) {
        setDone(true);
        onChanged();
      } else if (result.status === 409) {
        setProblem("admin.detail.version_conflict");
        onChanged();
      } else if (result.status === 422) {
        setProblem("members.error.invalid");
      } else {
        setProblem(result.status === 403 ? "members.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  const assigneeName = restaurant.assignee_name ?? t("admin.assignee.none");
  return (
    <section aria-labelledby="details-heading">
      <h2 id="details-heading">{t("admin.detail.details")}</h2>
      <dl className="shell-details">
        <dt>{t("admin.detail.status")}</dt>
        <dd>{t(`restaurant.status.${restaurant.status}`)}</dd>
        <dt>{t("admin.detail.access")}</dt>
        <dd>{t(`admin.access.${restaurant.dashboard_access}`)}</dd>
        <dt>{t("admin.detail.created")}</dt>
        <dd>{restaurant.created_at.slice(0, 10)}</dd>
        {canEdit ? null : (
          <>
            <dt>{t("admin.field.kind")}</dt>
            <dd>{t(`admin.kind.${restaurant.kind}`)}</dd>
            <dt>{t("admin.field.assignee")}</dt>
            <dd>{assigneeName}</dd>
          </>
        )}
      </dl>
      {canEdit ? (
        <form className="shell-panel" onSubmit={(e) => void submit(e)}>
          <FormError error={problem} />
          {done ? (
            <p role="status" className="shell-ok">
              {t("admin.detail.saved")}
            </p>
          ) : null}
          <div className="auth-field">
            <label htmlFor={kindId}>{t("admin.field.kind")}</label>
            <select
              id={kindId}
              className="shell-select"
              value={kind}
              onChange={(e) => setKind(e.target.value as RestaurantKind)}
            >
              {KINDS.map((k) => (
                <option key={k} value={k}>
                  {t(`admin.kind.${k}`)}
                </option>
              ))}
            </select>
          </div>
          <div className="auth-field">
            <label htmlFor={assigneeId}>{t("admin.field.assignee")}</label>
            <select
              id={assigneeId}
              className="shell-select"
              value={assignee}
              onChange={(e) => setAssignee(e.target.value)}
            >
              <option value="">{t("admin.assignee.none")}</option>
              {assignees.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.full_name}
                </option>
              ))}
            </select>
          </div>
          <button type="submit" className="auth-primary" disabled={busy}>
            {t("admin.detail.save")}
          </button>
        </form>
      ) : null}
    </section>
  );
}
