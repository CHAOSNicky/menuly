import { useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, FormError, useAuth } from "@menuly/auth-ui";
import { InviteLanguage, useInviteLanguage } from "@menuly/dashboard-shell";
import { TEAM_ROLES, inviteTeamMember } from "../adminApi";
import type { TeamRole } from "../adminApi";

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function TeamInvite({ onInvited }: { onInvited: () => void }) {
  const t = useT();
  const { client } = useAuth();
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [role, setRole] = useState<TeamRole>("support");
  const [language, setLanguage] = useInviteLanguage();
  const [errors, setErrors] = useState<{ email?: MessageKey; name?: MessageKey }>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  const roleId = useId();

  async function submit(event: FormEvent) {
    event.preventDefault();
    const cleanEmail = email.trim();
    const cleanName = name.trim();
    const found: typeof errors = {};
    if (cleanEmail.length > 320 || !EMAIL.test(cleanEmail)) found.email = "members.error.email";
    if (cleanName === "" || [...cleanName].length > 120) found.name = "members.error.name";
    setErrors(found);
    setProblem(null);
    setDone(false);
    if (found.email || found.name) return;
    setBusy(true);
    try {
      const result = await inviteTeamMember(client, {
        email: cleanEmail,
        full_name: cleanName,
        role,
        ui_locale: language,
      } as Parameters<typeof inviteTeamMember>[1]);
      if (result.ok) {
        setDone(true);
        setEmail("");
        setName("");
        onInvited();
      } else if (result.status === 409 && result.code === "email_unavailable") {
        setErrors({ email: "admin.team.error.email_unavailable" });
      } else if (result.status === 400 || result.status === 422) {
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

  return (
    <form className="shell-panel" onSubmit={(e) => void submit(e)} noValidate>
      <h2>{t("admin.team.invite.title")}</h2>
      <FormError error={problem} />
      {done ? (
        <p role="status" className="shell-ok">
          {t("members.invite.sent")}
        </p>
      ) : null}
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
          onChange={(e) => setRole(e.target.value as TeamRole)}
        >
          {TEAM_ROLES.map((r) => (
            <option key={r} value={r}>
              {t(`admin.team.role.${r}`)}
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
