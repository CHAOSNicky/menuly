import { useCallback, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import type { ApiClient, components } from "@menuly/api-client";
import type { Outcome } from "@menuly/dashboard-shell";
import { Field, useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import {
  createReview,
  getAdminMenu,
  getReviewAssignees,
  sendReview,
  updateReview,
} from "./reviewsApi";

type Draft = components["schemas"]["Draft"];

// The request being edited: a draft read from the server.
export type BuilderRequest = {
  id: string;
  title: string;
  assigned_to: string | null;
  version: number;
  targets: { revision_id: string }[];
};

const STATE_LABEL: Partial<Record<Draft["state"], MessageKey>> = {
  draft: "menu.item.draft",
  internal_review: "menu.item.state.internal_review",
  awaiting_approval: "menu.item.state.awaiting_approval",
};

// A review request takes revisions in these states (the API's create and edit).
const OPEN_STATES: Draft["state"][] = ["draft", "internal_review", "awaiting_approval"];

type Row = { revisionId: string; name: string; state: MessageKey };
type Notice = { kind: "ok" | "error"; message: MessageKey } | null;

const ERROR_KEY: Record<string, MessageKey> = {
  version_conflict: "reviews.builder.error.version_conflict",
  review_state: "reviews.builder.error.review_state",
  target_not_open: "reviews.builder.error.target_not_open",
  target_in_open_review: "reviews.builder.error.target_in_open_review",
};

const FIELD_KEY: Record<string, MessageKey> = {
  title_required: "reviews.builder.error.title_required",
  title_invalid: "reviews.builder.error.title_invalid",
  assignee_invalid: "admin.error.assignee_invalid",
  revisions_required: "reviews.builder.error.revisions_required",
  too_many_revisions: "reviews.builder.error.too_many_revisions",
};

type BuilderData = { rows: Row[]; assignees: { id: string; full_name: string }[] };

// A message the builder before this page left in the navigation state (a send that failed).
function navigationFlash(state: unknown): Notice {
  const flash = (state as { flash?: Notice } | null)?.flash;
  return flash && (flash.kind === "ok" || flash.kind === "error") ? flash : null;
}

async function loadBuilder(client: ApiClient, rid: string): Promise<Outcome<BuilderData>> {
  const [menu, assignees] = await Promise.all([
    getAdminMenu(client, rid),
    getReviewAssignees(client),
  ]);
  if (!menu.ok || !menu.data || !assignees.ok || !assignees.data) {
    return { ok: false, status: 0, code: undefined, errors: undefined, data: undefined };
  }
  const rows: Row[] = [];
  for (const category of menu.data.categories) {
    for (const item of category.items) {
      const label = item.draft ? STATE_LABEL[item.draft.state] : undefined;
      if (!item.draft || !OPEN_STATES.includes(item.draft.state) || !label) continue;
      rows.push({
        revisionId: item.draft.revision_id,
        name: item.name ?? item.draft.content.name_en,
        state: label,
      });
    }
  }
  return {
    ok: true,
    status: 200,
    code: undefined,
    errors: undefined,
    data: { rows, assignees: assignees.data.assignees },
  };
}

// The request builder: the restaurant's items with an open revision as checkboxes, a title and
// an assignee. Save keeps a draft; Send saves, then sends it to the restaurant. `onStale` reads
// the request again after a save or a 409 `version_conflict`.
export function RequestBuilder({
  rid,
  request,
  onStale,
}: {
  rid: string;
  request?: BuilderRequest;
  onStale?: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(() => loadBuilder(client, rid), [client, rid]);
  const { state, retry, reload } = useLoad(fetcher);
  // A message that outlives the form: the form is built again when the request is read again.
  const location = useLocation();
  const [flash, setFlash] = useState<{ notice: Notice; n: number }>(() => ({
    notice: navigationFlash(location.state),
    n: 0,
  }));

  if (state.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (state.status === "error") {
    return <LoadError message="reviews.builder.load_failed" onRetry={retry} />;
  }
  return (
    <BuilderForm
      key={request ? `${request.id}-${request.version}-${flash.n}` : "new"}
      rid={rid}
      request={request}
      rows={state.data.rows}
      assignees={state.data.assignees}
      flash={flash.notice}
      refresh={reload}
      onReread={(message) => {
        setFlash((was) => ({ notice: message, n: was.n + 1 }));
        onStale?.();
      }}
    />
  );
}

function BuilderForm({
  rid,
  request,
  rows,
  assignees,
  flash,
  refresh,
  onReread,
}: {
  rid: string;
  request: BuilderRequest | undefined;
  rows: Row[];
  assignees: { id: string; full_name: string }[];
  flash: Notice;
  refresh: () => void;
  onReread: (message: Notice) => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const navigate = useNavigate();
  const [title, setTitle] = useState(request?.title ?? "");
  const [assignee, setAssignee] = useState(request?.assigned_to ?? "");
  const [chosen, setChosen] = useState<Set<string>>(
    () => new Set(request?.targets.map((target) => target.revision_id) ?? []),
  );
  const [errors, setErrors] = useState<{
    title?: MessageKey;
    assignee?: MessageKey;
    items?: MessageKey;
  }>({});
  const [notice, setNotice] = useState<Notice>(flash);
  const [busy, setBusy] = useState(false);

  function toggle(revisionId: string) {
    setChosen((was) => {
      const next = new Set(was);
      if (!next.delete(revisionId)) next.add(revisionId);
      return next;
    });
  }

  // Only items that are still listed go in: a revision that stopped being open drops out.
  const listed = rows.filter((row) => chosen.has(row.revisionId)).map((row) => row.revisionId);

  async function submit(event: { preventDefault(): void }, send: boolean) {
    event.preventDefault();
    setNotice(null);
    const next: typeof errors = {};
    const trimmed = title.trim();
    if (trimmed === "") next.title = "reviews.builder.error.title_required";
    else if ([...trimmed].length > 100) next.title = "reviews.builder.error.title_invalid";
    if (listed.length === 0) next.items = "reviews.builder.error.revisions_required";
    else if (listed.length > 300) next.items = "reviews.builder.error.too_many_revisions";
    setErrors(next);
    if (Object.keys(next).length > 0) return;

    setBusy(true);
    try {
      const body = {
        title: trimmed,
        assigned_to: assignee === "" ? null : assignee,
        revision_ids: listed,
      };
      const saved = request
        ? await updateReview(client, rid, request.id, { version: request.version, ...body })
        : await createReview(client, rid, body);
      if (!saved.ok || !saved.data) {
        fail(saved.status, saved.code, saved.errors);
        return;
      }
      const id = saved.data.id;
      if (send) {
        const sent = await sendReview(client, rid, id, saved.data.version);
        if (!sent.ok) {
          fail(sent.status, sent.code, sent.errors, { newId: request ? null : id });
          return;
        }
        void navigate(`/restaurants/${rid}/reviews/${id}`);
        return;
      }
      if (request) {
        onReread({ kind: "ok", message: "reviews.builder.saved" });
      } else void navigate(`/restaurants/${rid}/reviews/${id}`);
    } catch {
      setNotice({ kind: "error", message: "auth.error.generic" });
    } finally {
      setBusy(false);
    }
  }

  // `after` is set when the request was saved and the send failed: a new request moves to its
  // page with the message; an existing one is read again (the save raised its version).
  function fail(
    status: number,
    code: string | undefined,
    fields?: Record<string, string>,
    after?: { newId: string | null },
  ) {
    const show = (message: Notice, reread = false) => {
      if (after?.newId) {
        void navigate(`/restaurants/${rid}/reviews/${after.newId}`, { state: { flash: message } });
      } else if (reread || after) onReread(message);
      else setNotice(message);
    };
    if (status === 409) {
      const key = ERROR_KEY[code ?? ""] ?? "reviews.builder.error.version_conflict";
      if (code === "target_not_open" || code === "target_in_open_review") refresh();
      show({ kind: "error", message: key }, code === "version_conflict" || code === "review_state");
    } else if (status === 422 && !after) {
      const next: typeof errors = {};
      let revisionsChanged = false;
      for (const [field, value] of Object.entries(fields ?? {})) {
        const key = FIELD_KEY[value];
        if (field === "title" && key) next.title = key;
        else if (field === "assigned_to" && key) next.assignee = key;
        else if (field === "revision_ids" && key) next.items = key;
        else if (field.startsWith("revision_ids[")) revisionsChanged = true;
      }
      setErrors(next);
      if (revisionsChanged) {
        setNotice({ kind: "error", message: "reviews.builder.error.revisions_changed" });
        refresh();
      } else if (Object.keys(next).length === 0) {
        setNotice({ kind: "error", message: "auth.error.generic" });
      }
    } else {
      show({
        kind: "error",
        message: status === 403 ? "item.error.forbidden" : "auth.error.generic",
      });
    }
  }

  return (
    <form
      className="review-builder"
      noValidate
      onSubmit={(event) => void submit(event, false)}
      aria-labelledby="builder-heading"
    >
      <p>
        <Link to={`/restaurants/${rid}/reviews`}>{t("review.back")}</Link>
      </p>
      <h1 id="builder-heading">
        {t(request ? "reviews.builder.title_edit" : "reviews.builder.title_new")}
      </h1>
      <Field
        label={t("reviews.builder.title_field")}
        value={title}
        onChange={setTitle}
        maxLength={100}
        {...(errors.title ? { error: t(errors.title) } : {})}
      />
      <div className="auth-field">
        <label htmlFor="builder-assignee">{t("admin.field.assignee")}</label>
        <select
          id="builder-assignee"
          className="shell-select"
          value={assignee}
          aria-invalid={errors.assignee ? true : undefined}
          onChange={(e) => setAssignee(e.target.value)}
        >
          <option value="">{t("admin.assignee.none")}</option>
          {assignees.map((a) => (
            <option key={a.id} value={a.id}>
              {a.full_name}
            </option>
          ))}
        </select>
        {errors.assignee ? (
          <p className="auth-error auth-field-error">{t(errors.assignee)}</p>
        ) : null}
      </div>
      <fieldset className="review-builder-items">
        <legend>{t("reviews.builder.items")}</legend>
        {rows.length === 0 ? <p>{t("reviews.builder.items_empty")}</p> : null}
        <ul>
          {rows.map((row) => (
            <li key={row.revisionId}>
              <label>
                <input
                  type="checkbox"
                  checked={chosen.has(row.revisionId)}
                  onChange={() => toggle(row.revisionId)}
                />
                {row.name}
              </label>{" "}
              <span className="menu-badge">{t(row.state)}</span>
            </li>
          ))}
        </ul>
        {errors.items ? (
          <p role="alert" className="auth-error auth-field-error">
            {t(errors.items)}
          </p>
        ) : null}
      </fieldset>
      {notice ? (
        <p
          role={notice.kind === "error" ? "alert" : "status"}
          className={notice.kind === "error" ? "auth-error" : "shell-ok"}
        >
          {t(notice.message)}
        </p>
      ) : null}
      <div className="menu-actions">
        <button type="submit" className="auth-secondary" disabled={busy}>
          {t("reviews.builder.save")}
        </button>
        <button
          type="button"
          className="auth-primary"
          disabled={busy}
          onClick={(event) => void submit(event, true)}
        >
          {t("reviews.builder.send")}
        </button>
      </div>
    </form>
  );
}
