import { useCallback, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, FormError, useAuth } from "@menuly/auth-ui";
import { InviteLanguage, outcome, useInviteLanguage } from "@menuly/dashboard-shell";
import type { components } from "@menuly/api-client";
import { inviteOwner } from "../adminApi";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";

type Member = components["schemas"]["Member"];

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function OwnerForm({
  rid,
  pending,
  onSent,
}: {
  rid: string;
  pending: Member | undefined;
  onSent: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [email, setEmail] = useState(pending?.email ?? "");
  const [name, setName] = useState(pending?.full_name ?? "");
  const [language, setLanguage] = useInviteLanguage();
  const [errors, setErrors] = useState<{ email?: MessageKey; name?: MessageKey }>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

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
      const result = await inviteOwner(client, rid, {
        email: cleanEmail,
        full_name: cleanName,
        ui_locale: language,
      });
      if (result.ok) {
        setDone(true);
        onSent();
      } else if (result.status === 409 && result.code === "owner_exists") {
        setProblem("admin.owner.error.owner_exists");
        onSent();
      } else if (result.status === 409 && result.code === "already_member") {
        setErrors({ email: "members.error.already_member" });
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
      <FormError error={problem} />
      {done ? (
        <p role="status" className="shell-ok">
          {t("members.invite.sent")}
        </p>
      ) : null}
      <Field
        label={t("admin.owner.email")}
        type="email"
        autoComplete="off"
        value={email}
        onChange={setEmail}
        error={errors.email ? t(errors.email) : null}
      />
      <Field
        label={t("admin.owner.name")}
        autoComplete="off"
        value={name}
        onChange={setName}
        error={errors.name ? t(errors.name) : null}
      />
      <InviteLanguage value={language} onChange={setLanguage} />
      <button type="submit" className="auth-primary" disabled={busy}>
        {t(pending ? "admin.owner.again" : "admin.owner.invite")}
      </button>
    </form>
  );
}

// The restaurant's Owner: who it is, or the form to invite one. The member list carries no
// expiry, so a pending invitation can always be sent again (the API starts a new link and
// ends the earlier one).
export function OwnerSection({
  rid,
  canInvite,
  onChanged,
}: {
  rid: string;
  canInvite: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(async () => {
    const result = await client.GET("/api/admin/restaurants/{rid}/members", {
      params: { path: { rid } },
    });
    return outcome(result);
  }, [client, rid]);
  const { state, reload, retry } = useLoad(fetcher);

  let body;
  if (state.status === "loading") {
    body = <p role="status">{t("common.loading")}</p>;
  } else if (state.status === "error") {
    body = <LoadError message="members.load_failed" onRetry={retry} />;
  } else {
    const owner = state.data.members.find((m) => m.is_owner);
    if (owner?.status === "active") {
      body = <p>{t("admin.owner.active", { name: owner.full_name })}</p>;
    } else {
      const pending = owner?.status === "invited" ? owner : undefined;
      body = (
        <>
          <p>{t(pending ? "admin.owner.pending" : "admin.owner.none")}</p>
          {canInvite ? (
            <OwnerForm
              key={pending?.id ?? "none"}
              rid={rid}
              pending={pending}
              onSent={() => {
                reload();
                onChanged();
              }}
            />
          ) : null}
        </>
      );
    }
  }
  return (
    <section aria-labelledby="owner-heading">
      <h2 id="owner-heading">{t("admin.owner.title")}</h2>
      {body}
    </section>
  );
}
