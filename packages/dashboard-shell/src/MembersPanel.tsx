import type { components } from "@menuly/api-client";
import { useCallback, useEffect, useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, FormError, useAuth } from "@menuly/auth-ui";
import { InviteLanguage, useInviteLanguage } from "./InviteLanguage";
import { changeRole, inviteMember, listMembers, outcome, removeMember } from "./membersApi";
import type { AssignableRole, Member, MemberApi, Outcome } from "./membersApi";
import { useReadOnly } from "./readOnly";
import { TableRegion } from "./TableRegion";
import { TransferForm } from "./TransferForm";

type Load = { status: "loading" } | { status: "error" } | { status: "ready"; members: Member[] };

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const ROLES: AssignableRole[] = ["manager", "staff"];

// The Owner is never removed from this panel; the team (the admin api) may end
// a pending Owner invitation, for example one left behind once another Owner
// became active.
function removable(m: Member, api: MemberApi): boolean {
  return !m.is_owner || (api === "admin" && m.status === "invited");
}

// The message for a refused change, by the problem code. The member list is read again
// after a conflict or a vanished member, so the next try starts from the truth.
function refusal(result: Outcome<unknown>): { key: MessageKey; reload: boolean } {
  if (result.status === 403) {
    return {
      key:
        result.code === "owner_protected"
          ? "members.error.owner_protected"
          : "members.error.forbidden",
      reload: false,
    };
  }
  if (result.status === 404) return { key: "members.error.not_found", reload: true };
  if (result.status === 409 && result.code === "version_conflict") {
    return { key: "members.error.version_conflict", reload: true };
  }
  if (result.status === 400) return { key: "members.error.invalid", reload: false };
  return { key: "auth.error.generic", reload: false };
}

function RoleSelect({
  label,
  value,
  onChange,
  disabled,
}: {
  label: string;
  value: string;
  onChange: (role: AssignableRole) => void;
  disabled?: boolean;
}) {
  const t = useT();
  return (
    <select
      className="shell-select"
      aria-label={label}
      value={value}
      disabled={disabled === true}
      onChange={(event) => onChange(event.target.value as AssignableRole)}
    >
      {ROLES.map((role) => (
        <option key={role} value={role}>
          {t(`members.role.${role}`)}
        </option>
      ))}
    </select>
  );
}

function roleLabel(t: ReturnType<typeof useT>, role: string): string {
  return role === "owner" || role === "manager" || role === "staff"
    ? t(`members.role.${role}`)
    : role;
}

// A restaurant's members: the list, role changes, removal with a confirmation, the
// invitation form and, for the team, the ownership transfer. `api` picks the endpoints:
// the restaurant's own, or the team's (D-101 (e)).
export function MembersPanel({
  rid,
  api,
  canTransfer = false,
}: {
  rid: string;
  api: MemberApi;
  canTransfer?: boolean;
}) {
  const t = useT();
  const { client, state } = useAuth();
  // A read-only restaurant lists its members and changes none of them.
  const readOnly = useReadOnly();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState<MessageKey | null>(null);
  const [removing, setRemoving] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const headingId = useId();
  // Counter access is given in the restaurant's own dashboard only (D-176).
  const canCounter =
    api === "restaurant" &&
    state.status === "signed_in" &&
    state.session.memberships.some(
      (m) => m.restaurant_id === rid && m.capabilities.includes("members.counter_access.manage"),
    );
  // Who has it, by membership; only Staff are listed.
  const [counter, setCounter] = useState<Map<string, boolean> | null>(null);
  const [counterFailed, setCounterFailed] = useState(false);

  useEffect(() => {
    if (!canCounter) return;
    let current = true;
    client.GET("/api/restaurants/{rid}/counter-access", { params: { path: { rid } } }).then(
      ({ data }) => {
        if (!current) return;
        if (data) setCounter(new Map(data.members.map((m) => [m.id, m.is_on])));
        setCounterFailed(!data);
      },
      () => {
        if (current) setCounterFailed(true);
      },
    );
    return () => {
      current = false;
    };
  }, [client, rid, canCounter, tick]);

  useEffect(() => {
    let current = true;
    listMembers(client, api, rid).then(
      (result) => {
        if (!current) return;
        const members = result.data?.members;
        setLoad(result.ok && members ? { status: "ready", members } : { status: "error" });
      },
      () => {
        if (current) setLoad({ status: "error" });
      },
    );
    return () => {
      current = false;
    };
  }, [client, api, rid, tick]);

  const reload = useCallback(() => setTick((n) => n + 1), []);

  // Runs one change and reports it: success clears the messages and reloads the list.
  // `handled` lets a form claim a refusal for one of its fields before the general message.
  async function act(
    run: () => Promise<Outcome<unknown>>,
    success: MessageKey | null,
    handled?: (result: Outcome<unknown>) => boolean,
  ): Promise<boolean> {
    setBusy(true);
    setProblem(null);
    setDone(null);
    try {
      const result = await run();
      if (result.ok) {
        setDone(success);
        reload();
        return true;
      }
      if (handled?.(result)) return false;
      const { key, reload: again } = refusal(result);
      setProblem(key);
      if (again) reload();
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
    return false;
  }

  let body;
  if (load.status === "loading") {
    body = <p role="status">{t("common.loading")}</p>;
  } else if (load.status === "error") {
    body = (
      <>
        <p role="alert" className="auth-error">
          {t("members.load_failed")}
        </p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setLoad({ status: "loading" });
            reload();
          }}
        >
          {t("common.retry")}
        </button>
      </>
    );
  } else if (load.members.length === 0) {
    body = <p>{t("members.empty")}</p>;
  } else {
    body = (
      <>
        {canCounter && counterFailed ? (
          <>
            <p role="alert" className="auth-error">
              {t("members.counter_load_failed")}
            </p>
            <button
              type="button"
              className="auth-link-button"
              onClick={() => {
                setCounterFailed(false);
                reload();
              }}
            >
              {t("common.retry")}
            </button>
          </>
        ) : null}
        <TableRegion label={t("members.table_label")}>
          <table className="shell-table">
            <thead>
              <tr>
                <th scope="col">{t("members.col.name")}</th>
                <th scope="col">{t("members.col.email")}</th>
                <th scope="col">{t("members.col.role")}</th>
                <th scope="col">{t("members.col.status")}</th>
                {canCounter ? <th scope="col">{t("members.counter_access")}</th> : null}
                {readOnly ? null : <th scope="col">{t("members.col.actions")}</th>}
              </tr>
            </thead>
            <tbody>
              {load.members.map((m) => (
                <tr key={m.id}>
                  <td>{m.full_name}</td>
                  <td>{m.email}</td>
                  <td>
                    {m.is_owner || readOnly ? (
                      roleLabel(t, m.is_owner ? "owner" : m.role)
                    ) : (
                      <RoleSelect
                        label={t("members.role.change_for", { name: m.full_name })}
                        value={m.role}
                        disabled={busy}
                        onChange={(role) =>
                          void act(
                            () => changeRole(client, api, rid, m.id, { role, version: m.version }),
                            null,
                          )
                        }
                      />
                    )}
                  </td>
                  <td>
                    {t(m.status === "invited" ? "members.status.invited" : "members.status.active")}
                  </td>
                  {canCounter ? (
                    <td>
                      {m.role === "staff" && m.status === "active" && !counter && !counterFailed
                        ? t("common.loading")
                        : null}
                      {m.role === "staff" && counter?.has(m.id) ? (
                        <input
                          type="checkbox"
                          aria-label={t("members.counter_access_for", { name: m.full_name })}
                          checked={counter.get(m.id) === true}
                          disabled={busy || readOnly}
                          onChange={(event) => {
                            const on = event.target.checked;
                            const show = (value: boolean) =>
                              setCounter((was) => new Map(was ?? []).set(m.id, value));
                            // Shown at once, and put back if the server says no.
                            show(on);
                            void act(async () => {
                              const result = outcome(
                                await client.PUT("/api/restaurants/{rid}/counter-access/{mid}", {
                                  params: { path: { rid, mid: m.id } },
                                  body: { is_on: on, from: !on },
                                }),
                              );
                              if (!result.ok) show(!on);
                              return result;
                            }, null);
                          }}
                        />
                      ) : null}
                    </td>
                  ) : null}
                  {readOnly ? null : (
                    <td>
                      {!removable(m, api) ? null : removing === m.id ? (
                        <div className="shell-confirm">
                          <span>{t("members.remove.confirm", { name: m.full_name })}</span>
                          <button
                            type="button"
                            className="auth-link-button"
                            disabled={busy}
                            onClick={() => {
                              setRemoving(null);
                              void act(() => removeMember(client, api, rid, m.id), null);
                            }}
                          >
                            {t("members.remove.yes")}
                          </button>
                          <button
                            type="button"
                            className="auth-link-button"
                            onClick={() => setRemoving(null)}
                          >
                            {t("members.remove.cancel")}
                          </button>
                        </div>
                      ) : (
                        <button
                          type="button"
                          className="auth-link-button"
                          disabled={busy}
                          onClick={() => setRemoving(m.id)}
                        >
                          {t("members.remove")}
                        </button>
                      )}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </TableRegion>
      </>
    );
  }

  const owner = load.status === "ready" ? load.members.find((m) => m.is_owner) : undefined;
  return (
    <section aria-labelledby={headingId}>
      <h2 id={headingId}>{t("members.title")}</h2>
      <FormError error={problem} />
      {done ? (
        <p role="status" className="shell-ok">
          {t(done)}
        </p>
      ) : null}
      {body}
      {load.status === "ready" && !readOnly ? (
        <InviteForm
          busy={busy}
          onInvite={(input, handled) =>
            act(() => inviteMember(client, api, rid, input), "members.invite.sent", handled)
          }
        />
      ) : null}
      {canTransfer && api === "admin" && load.status === "ready" && owner ? (
        <TransferForm
          rid={rid}
          owner={owner}
          members={load.members}
          onDone={() => {
            setProblem(null);
            setDone("members.transfer.done");
            reload();
          }}
          onReload={reload}
        />
      ) : null}
    </section>
  );
}

type InviteErrors = { email?: MessageKey; name?: MessageKey };

function InviteForm({
  busy,
  onInvite,
}: {
  busy: boolean;
  onInvite: (
    input: components["schemas"]["MemberInviteRequest"],
    handled: (result: Outcome<unknown>) => boolean,
  ) => Promise<boolean>;
}) {
  const t = useT();
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [role, setRole] = useState<AssignableRole>("manager");
  const [language, setLanguage] = useInviteLanguage();
  const [errors, setErrors] = useState<InviteErrors>({});
  const roleId = useId();

  async function submit(event: FormEvent) {
    event.preventDefault();
    const cleanEmail = email.trim();
    const cleanName = name.trim();
    const found: InviteErrors = {};
    if (cleanEmail.length > 320 || !EMAIL.test(cleanEmail)) found.email = "members.error.email";
    if (cleanName === "" || [...cleanName].length > 120) found.name = "members.error.name";
    setErrors(found);
    if (found.email || found.name) return;
    const input = { email: cleanEmail, full_name: cleanName, role, ui_locale: language };
    const sent = await onInvite(input, (result) => {
      // The one refusal that belongs to a field: the person is a member already.
      if (result.status === 409 && result.code === "already_member") {
        setErrors({ email: "members.error.already_member" });
        return true;
      }
      return false;
    });
    if (sent) {
      setEmail("");
      setName("");
    }
  }

  return (
    <form className="shell-panel" onSubmit={(event) => void submit(event)} noValidate>
      <h3>{t("members.invite.title")}</h3>
      <Field
        label={t("members.invite.email")}
        type="email"
        autoComplete="off"
        value={email}
        onChange={setEmail}
        error={errors.email ? t(errors.email) : null}
      />
      <Field
        label={t("members.invite.name")}
        autoComplete="off"
        value={name}
        onChange={setName}
        error={errors.name ? t(errors.name) : null}
      />
      <div className="auth-field">
        <label htmlFor={roleId}>{t("members.invite.role")}</label>
        <select
          id={roleId}
          className="shell-select"
          value={role}
          onChange={(event) => setRole(event.target.value as AssignableRole)}
        >
          {ROLES.map((r) => (
            <option key={r} value={r}>
              {t(`members.role.${r}`)}
            </option>
          ))}
        </select>
      </div>
      <InviteLanguage value={language} onChange={setLanguage} />
      <button type="submit" className="auth-primary" disabled={busy}>
        {t("members.invite.send")}
      </button>
    </form>
  );
}
