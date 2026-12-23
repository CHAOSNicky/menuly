import { useCallback, useState } from "react";
import type { components } from "@menuly/api-client";
import { Link } from "react-router";
import { formatIst } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { getQueue } from "./reviewsApi";
import type { AssigneeFilter, StateFilter } from "./reviewsApi";

const STATE_LABEL: Record<components["schemas"]["ReviewQueueRow"]["state"], MessageKey> = {
  draft: "review.state.draft",
  sent_to_owner: "review.state.sent_to_owner",
  completed: "review.state.completed",
  partially_completed: "review.state.partially_completed",
  cancelled: "review.state.cancelled",
};

const ASSIGNEE_LABEL: Record<AssigneeFilter, MessageKey> = {
  me: "admin.assignee.me",
  unassigned: "admin.assignee.none",
  any: "admin.assignee.all",
};

// The review requests of every restaurant, newest first, filtered by assignee and by open or
// closed (D-40). Needs `content.review`.
export function Queue() {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const [assignee, setAssignee] = useState<AssigneeFilter>("me");
  const [state, setState] = useState<StateFilter>("open");
  const fetcher = useCallback(() => getQueue(client, assignee, state), [client, assignee, state]);
  const { state: load, retry } = useLoad(fetcher);

  return (
    <>
      <h1>{t("reviews.title")}</h1>
      <div className="shell-filters">
        <div className="auth-field">
          <label htmlFor="queue-assignee">{t("admin.field.assignee")}</label>
          <select
            id="queue-assignee"
            className="shell-select"
            value={assignee}
            onChange={(e) => setAssignee(e.target.value as AssigneeFilter)}
          >
            {(Object.keys(ASSIGNEE_LABEL) as AssigneeFilter[]).map((key) => (
              <option key={key} value={key}>
                {t(ASSIGNEE_LABEL[key])}
              </option>
            ))}
          </select>
        </div>
        <div className="auth-field">
          <label htmlFor="queue-state">{t("reviews.queue.state")}</label>
          <select
            id="queue-state"
            className="shell-select"
            value={state}
            onChange={(e) => setState(e.target.value as StateFilter)}
          >
            <option value="open">{t("reviews.queue.state.open")}</option>
            <option value="closed">{t("reviews.queue.state.closed")}</option>
          </select>
        </div>
      </div>
      {load.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {load.status === "error" ? (
        <LoadError message="reviews.queue.load_failed" onRetry={retry} />
      ) : null}
      {load.status === "ready" && load.data.review_requests.length === 0 ? (
        <p>{t("reviews.queue.empty")}</p>
      ) : null}
      {load.status === "ready" && load.data.review_requests.length > 0 ? (
        <ul className="review-list">
          {load.data.review_requests.map((r) => (
            <li key={r.id} className="review-list-item">
              <Link
                to={
                  r.kind === "onboarding"
                    ? `/restaurants/${r.restaurant_id}`
                    : `/restaurants/${r.restaurant_id}/reviews/${r.id}`
                }
              >
                {r.title}
              </Link>
              <span>{r.restaurant_name}</span>
              {r.locale ? (
                <span className="menu-badge">{t(`language.name.${r.locale}`)}</span>
              ) : null}
              <span className="menu-badge">{t(STATE_LABEL[r.state])}</span>
              <span>{r.assignee_name ?? t("admin.assignee.none")}</span>
              <span>
                {t("reviews.queue.counts", {
                  pending: String(r.pending_count),
                  approved: String(r.approved_count),
                  changes: String(r.changes_requested_count),
                })}
              </span>
              {r.sent_at ? (
                <span className="auth-hint">
                  {t("reviews.list.sent", { date: formatIst(r.sent_at, locale, true) })}
                </span>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
    </>
  );
}
