import { useCallback, useEffect, useState } from "react";
import type { ApiClient, components } from "@menuly/api-client";
import type { Outcome } from "@menuly/dashboard-shell";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { outcome } from "@menuly/dashboard-shell";
import { listAssignees } from "../adminApi";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";

type Assignee = NonNullable<Awaited<ReturnType<typeof listAssignees>>["data"]>["assignees"][number];
type Approval = components["schemas"]["OnboardingApproval"];

const CONFLICT: Record<string, MessageKey> = {
  changes_open: "send_menu.error.changes_open",
  menu_empty: "send_menu.error.menu_empty",
  draft_save_again: "send_menu.error.draft_save_again",
};

type Standing = {
  onboarding: "open" | "waiting" | "ended";
  approval: Approval | null;
};

// Where the menu stands, with the approval that is open while one is.
async function read(client: ApiClient, rid: string): Promise<Outcome<Standing>> {
  const params = { params: { path: { rid } } };
  const menu = outcome(await client.GET("/api/admin/restaurants/{rid}/menu", params));
  if (!menu.ok || !menu.data) return { ...menu, data: undefined };
  const onboarding = menu.data.onboarding;
  if (onboarding !== "waiting") return { ...menu, data: { onboarding, approval: null } };
  const current = outcome(
    await client.GET("/api/admin/restaurants/{rid}/onboarding-approvals/current", params),
  );
  return { ...current, data: current.data ? { onboarding, approval: current.data } : undefined };
}

// Sending the whole menu for the restaurant's first approval, and, while it waits, taking it
// back or changing who follows it up (D-116). Needs `review.request.send`.
export function SendMenu({ rid }: { rid: string }) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(() => read(client, rid), [client, rid]);
  const { state, reload, retry } = useLoad(fetcher);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [unchecked, setUnchecked] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);

  async function run(
    call: () => Promise<{ ok: boolean; status: number; code: string | undefined }>,
  ): Promise<boolean> {
    setBusy(true);
    setProblem(null);
    try {
      const result = await call();
      if (!result.ok) {
        setProblem(
          result.status === 409
            ? (CONFLICT[result.code ?? ""] ?? "send_menu.error.stale")
            : result.status === 403
              ? "item.error.forbidden"
              : "auth.error.generic",
        );
      }
      if (result.ok || result.status === 409) reload();
      return result.ok;
    } catch {
      setProblem("auth.error.generic");
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function send() {
    setUnchecked(null);
    await run(async () => {
      const result = outcome(
        await client.POST("/api/admin/restaurants/{rid}/onboarding-approvals", {
          params: { path: { rid } },
          body: {},
        }),
      );
      if (result.ok) setUnchecked(result.data?.unchecked_translations ?? 0);
      return result;
    });
  }

  return (
    <section aria-labelledby="send-menu-heading">
      <h2 id="send-menu-heading">{t("send_menu.title")}</h2>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {unchecked !== null ? (
        <p role="status" className="shell-ok">
          {t("send_menu.sent")}
        </p>
      ) : null}
      {unchecked ? <p>{t("send_menu.unchecked", { n: String(unchecked) })}</p> : null}
      {state.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {state.status === "error" ? (
        <LoadError message="menu_approval.load_failed" onRetry={retry} />
      ) : null}
      {state.status !== "ready" ? null : state.data.onboarding === "ended" ? (
        <p>{t("send_menu.ended")}</p>
      ) : state.data.approval === null ? (
        <button type="button" className="auth-primary" disabled={busy} onClick={() => void send()}>
          {t("send_menu.send")}
        </button>
      ) : (
        <Waiting
          key={state.data.approval.version}
          rid={rid}
          approval={state.data.approval}
          busy={busy}
          run={run}
        />
      )}
    </section>
  );
}

function Waiting({
  rid,
  approval,
  busy,
  run,
}: {
  rid: string;
  approval: Approval;
  busy: boolean;
  run: (
    call: () => Promise<{ ok: boolean; status: number; code: string | undefined }>,
  ) => Promise<boolean>;
}) {
  const t = useT();
  const { client } = useAuth();
  const [assignees, setAssignees] = useState<Assignee[]>([]);
  const [person, setPerson] = useState(approval.assigned_to ?? "");
  const [asking, setAsking] = useState(false);
  const [saved, setSaved] = useState(false);
  const path = { rid, id: approval.id };

  useEffect(() => {
    let live = true;
    listAssignees(client).then(
      (result) => {
        if (live && result.ok && result.data) setAssignees(result.data.assignees);
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);

  async function change() {
    setSaved(false);
    const ok = await run(async () =>
      outcome(
        await client.PUT("/api/admin/restaurants/{rid}/onboarding-approvals/{id}/assignee", {
          params: { path },
          body: { assigned_to: person === "" ? null : person, version: approval.version },
        }),
      ),
    );
    setSaved(ok);
  }

  const cancel = () =>
    run(async () =>
      outcome(
        await client.POST("/api/admin/restaurants/{rid}/onboarding-approvals/{id}/cancel", {
          params: { path },
          body: { version: approval.version },
        }),
      ),
    );

  return (
    <>
      <p>{t("send_menu.waiting")}</p>
      <div className="auth-field">
        <label htmlFor="send-menu-person">{t("send_menu.person")}</label>
        <select
          id="send-menu-person"
          className="shell-select"
          value={person}
          onChange={(e) => setPerson(e.target.value)}
        >
          <option value="">{t("admin.assignee.none")}</option>
          {assignees.map((a) => (
            <option key={a.id} value={a.id}>
              {a.full_name}
            </option>
          ))}
        </select>
      </div>
      <button
        type="button"
        className="auth-link-button"
        disabled={busy}
        onClick={() => void change()}
      >
        {t("send_menu.change_person")}
      </button>
      {saved ? (
        <p role="status" className="shell-ok">
          {t("send_menu.saved")}
        </p>
      ) : null}
      {asking ? (
        <div className="shell-confirm">
          <span>{t("send_menu.cancel_confirm")}</span>
          <button
            type="button"
            className="auth-primary"
            disabled={busy}
            onClick={() => void cancel()}
          >
            {t("send_menu.cancel_yes")}
          </button>
          <button type="button" className="auth-link-button" onClick={() => setAsking(false)}>
            {t("send_menu.keep")}
          </button>
        </div>
      ) : (
        <button type="button" className="auth-link-button" onClick={() => setAsking(true)}>
          {t("send_menu.cancel")}
        </button>
      )}
    </>
  );
}
