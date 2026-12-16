import { useCallback, useId, useState } from "react";
import { useT } from "@menuly/i18n";
import { TableRegion } from "@menuly/dashboard-shell";
import type { MessageKey } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { useSession } from "@menuly/dashboard-shell";
import type { Outcome } from "@menuly/dashboard-shell";
import {
  TEAM_ROLES,
  VERIFICATION_METHODS,
  disableUser,
  listTeam,
  resetTotp,
  setRoles,
} from "../adminApi";
import type { InternalUser, TeamRole, VerificationMethod } from "../adminApi";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { TeamInvite } from "./TeamInvite";

type Pending = { id: string; kind: "disable" | "reset" } | null;

// The message for a refused team change, by status and problem code.
function refusal(result: Outcome<unknown>): MessageKey {
  if (result.status === 409 && result.code === "platform_owner_minimum") {
    return "admin.team.error.platform_owner_minimum";
  }
  if (result.status === 403 && result.code === "own_factor") return "admin.team.error.own_factor";
  if (result.status === 403) return "members.error.forbidden";
  if (result.status === 400 || result.status === 422) return "members.error.invalid";
  return "auth.error.generic";
}

function isTeamRole(role: string | undefined): role is TeamRole {
  return TEAM_ROLES.some((r) => r === role);
}

export function TeamList() {
  const t = useT();
  const { client } = useAuth();
  const { session } = useSession();
  const canReset = session.internal_capabilities.includes("auth.totp.reset");
  const fetcher = useCallback(() => listTeam(client), [client]);
  const { state, reload, retry } = useLoad(fetcher);
  const [pending, setPending] = useState<Pending>(null);
  const [method, setMethod] = useState<"" | VerificationMethod>("");
  const [methodError, setMethodError] = useState(false);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const methodId = useId();

  async function act(run: () => Promise<Outcome<unknown>>, success: MessageKey): Promise<void> {
    setBusy(true);
    setProblem(null);
    setDone(null);
    try {
      const result = await run();
      if (result.ok) {
        setDone(success);
        setPending(null);
        reload();
      } else {
        setProblem(refusal(result));
        if (result.status === 404 || result.status === 409) reload();
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  let body;
  if (state.status === "loading") {
    body = <p role="status">{t("common.loading")}</p>;
  } else if (state.status === "error") {
    body = <LoadError message="admin.team.load_failed" onRetry={retry} />;
  } else if (state.data.users.length === 0) {
    body = <p>{t("admin.team.empty")}</p>;
  } else {
    body = (
      <TableRegion label={t("admin.team.table_label")}>
        <table className="shell-table">
          <thead>
            <tr>
              <th scope="col">{t("admin.team.col.name")}</th>
              <th scope="col">{t("admin.team.col.email")}</th>
              <th scope="col">{t("admin.team.col.role")}</th>
              <th scope="col">{t("admin.team.col.status")}</th>
              <th scope="col">{t("admin.team.col.two_step")}</th>
              <th scope="col">{t("admin.team.col.actions")}</th>
            </tr>
          </thead>
          <tbody>
            {state.data.users.map((u: InternalUser) => {
              const own = u.id === session.user.id;
              const active = u.status !== "disabled";
              const current = u.roles[0];
              return (
                <tr key={u.id}>
                  <td>{u.full_name}</td>
                  <td>{u.email}</td>
                  <td>
                    {active ? (
                      <select
                        className="shell-select"
                        aria-label={t("members.role.change_for", { name: u.full_name })}
                        value={u.roles.length === 1 && isTeamRole(current) ? current : ""}
                        disabled={busy}
                        onChange={(e) =>
                          void act(
                            () => setRoles(client, u.id, [e.target.value]),
                            "admin.team.roles_changed",
                          )
                        }
                      >
                        {u.roles.length === 1 && isTeamRole(current) ? null : <option value="" />}
                        {TEAM_ROLES.map((r) => (
                          <option key={r} value={r}>
                            {t(`admin.team.role.${r}`)}
                          </option>
                        ))}
                      </select>
                    ) : (
                      u.roles.map((r) => (isTeamRole(r) ? t(`admin.team.role.${r}`) : r)).join(", ")
                    )}
                  </td>
                  <td>{t(`admin.team.status.${u.status}`)}</td>
                  <td>
                    {t(u.totp_enrolled ? "admin.team.two_step.on" : "admin.team.two_step.off")}
                  </td>
                  <td>
                    {pending?.id === u.id ? (
                      <div className="shell-confirm">
                        {pending.kind === "disable" ? (
                          <span>{t("admin.team.disable.confirm", { name: u.full_name })}</span>
                        ) : (
                          <>
                            <label htmlFor={methodId}>{t("admin.team.reset.method")}</label>
                            <select
                              id={methodId}
                              className="shell-select"
                              value={method}
                              onChange={(e) => {
                                setMethod(e.target.value as "" | VerificationMethod);
                                setMethodError(false);
                              }}
                            >
                              <option value="">{t("admin.team.reset.choose")}</option>
                              {VERIFICATION_METHODS.map((m) => (
                                <option key={m} value={m}>
                                  {t(`admin.team.reset.${m}`)}
                                </option>
                              ))}
                            </select>
                            {methodError ? (
                              <p className="auth-error auth-field-error">
                                {t("admin.team.reset.error")}
                              </p>
                            ) : null}
                          </>
                        )}
                        <button
                          type="button"
                          className="auth-link-button"
                          disabled={busy}
                          onClick={() => {
                            if (pending.kind === "disable") {
                              void act(() => disableUser(client, u.id), "admin.team.disabled");
                            } else if (method === "") {
                              setMethodError(true);
                            } else {
                              void act(
                                () => resetTotp(client, u.id, method),
                                "admin.team.reset.done",
                              );
                            }
                          }}
                        >
                          {t(
                            pending.kind === "disable"
                              ? "admin.team.disable.yes"
                              : "admin.team.reset.yes",
                          )}
                        </button>
                        <button
                          type="button"
                          className="auth-link-button"
                          onClick={() => setPending(null)}
                        >
                          {t("members.remove.cancel")}
                        </button>
                      </div>
                    ) : (
                      <>
                        {active && !own ? (
                          <button
                            type="button"
                            className="auth-link-button"
                            disabled={busy}
                            onClick={() => {
                              setPending({ id: u.id, kind: "disable" });
                              setProblem(null);
                            }}
                          >
                            {t("admin.team.disable")}
                          </button>
                        ) : null}
                        {canReset && active && !own ? (
                          <button
                            type="button"
                            className="auth-link-button"
                            disabled={busy}
                            onClick={() => {
                              setPending({ id: u.id, kind: "reset" });
                              setMethod("");
                              setMethodError(false);
                              setProblem(null);
                            }}
                          >
                            {t("admin.team.reset")}
                          </button>
                        ) : null}
                      </>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </TableRegion>
    );
  }

  return (
    <>
      <h1>{t("admin.team.title")}</h1>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {done ? (
        <p role="status" className="shell-ok">
          {t(done)}
        </p>
      ) : null}
      {body}
      <TeamInvite onInvited={reload} />
    </>
  );
}
