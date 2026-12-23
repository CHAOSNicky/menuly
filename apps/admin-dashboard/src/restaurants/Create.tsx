import { useEffect, useId, useState } from "react";
import type { FormEvent } from "react";
import { Navigate } from "react-router";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, FormError, useAuth } from "@menuly/auth-ui";
import { InviteLanguage, useInviteLanguage } from "@menuly/dashboard-shell";
import { createRestaurant, KINDS, listAssignees } from "../adminApi";
import type { Assignee, RestaurantKind } from "../adminApi";

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

type Errors = Partial<
  Record<
    "display_name" | "slug" | "kind" | "assigned_to" | "owner_email" | "owner_full_name",
    MessageKey
  >
>;

// What a 422 names, mapped to the message of its field. The slug codes are D-02's.
const SERVER: Record<string, Record<string, MessageKey>> = {
  slug: {
    slug_invalid: "admin.error.slug_invalid",
    slug_reserved: "admin.error.slug_reserved",
    slug_taken: "admin.error.slug_taken",
  },
  display_name: { display_name_invalid: "members.error.name" },
  kind: { kind_invalid: "admin.error.kind_invalid" },
  assigned_to: { assignee_invalid: "admin.error.assignee_invalid" },
  owner_email: { invalid: "members.error.email" },
  owner_full_name: { invalid: "members.error.name" },
};

export function CreateRestaurant() {
  const t = useT();
  const { client } = useAuth();
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [kind, setKind] = useState<RestaurantKind>("test");
  const [assignee, setAssignee] = useState("");
  const [withOwner, setWithOwner] = useState(false);
  const [ownerEmail, setOwnerEmail] = useState("");
  const [ownerName, setOwnerName] = useState("");
  const [ownerLanguage, setOwnerLanguage] = useInviteLanguage();
  const [assignees, setAssignees] = useState<Assignee[]>([]);
  const [errors, setErrors] = useState<Errors>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState<string | null>(null);
  const kindId = useId();
  const assigneeId = useId();
  const ownerToggleId = useId();

  useEffect(() => {
    let current = true;
    listAssignees(client).then(
      (result) => {
        if (current && result.ok && result.data) setAssignees(result.data.assignees);
      },
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [client]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const cleanName = name.trim();
    const cleanSlug = slug.trim().toLowerCase();
    const found: Errors = {};
    if (cleanName === "" || [...cleanName].length > 120) found.display_name = "members.error.name";
    if (withOwner) {
      const email = ownerEmail.trim();
      const person = ownerName.trim();
      if (email.length > 320 || !EMAIL.test(email)) found.owner_email = "members.error.email";
      if (person === "" || [...person].length > 120) found.owner_full_name = "members.error.name";
    }
    setErrors(found);
    setProblem(null);
    if (Object.keys(found).length > 0) return;
    setBusy(true);
    try {
      const result = await createRestaurant(client, {
        display_name: cleanName,
        slug: cleanSlug,
        kind,
        ...(assignee === "" ? {} : { assigned_to: assignee }),
        ...(withOwner
          ? {
              owner: {
                email: ownerEmail.trim(),
                full_name: ownerName.trim(),
                ui_locale: ownerLanguage,
              },
            }
          : {}),
      });
      if (result.ok && result.data) {
        setCreated(result.data.id);
      } else if (result.status === 422 && result.errors) {
        const server: Errors = {};
        for (const [field, code] of Object.entries(result.errors)) {
          const message = SERVER[field]?.[code];
          if (message) server[field as keyof Errors] = message;
        }
        setErrors(server);
        if (Object.keys(server).length === 0) setProblem("auth.error.generic");
      } else {
        setProblem(result.status === 403 ? "members.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  if (created !== null) return <Navigate to={`/restaurants/${created}`} replace />;

  return (
    <>
      <h1>{t("admin.create.title")}</h1>
      <form className="shell-panel" onSubmit={(e) => void submit(e)} noValidate>
        <FormError error={problem} />
        <Field
          label={t("admin.create.display_name")}
          value={name}
          onChange={setName}
          autoComplete="off"
          error={errors.display_name ? t(errors.display_name) : null}
        />
        <Field
          label={t("admin.create.slug")}
          value={slug}
          onChange={setSlug}
          autoComplete="off"
          hint={t("admin.create.slug_hint")}
          error={errors.slug ? t(errors.slug) : null}
        />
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
          {errors.kind ? <p className="auth-error auth-field-error">{t(errors.kind)}</p> : null}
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
          {errors.assigned_to ? (
            <p className="auth-error auth-field-error">{t(errors.assigned_to)}</p>
          ) : null}
        </div>
        <div className="auth-field shell-check">
          <input
            id={ownerToggleId}
            type="checkbox"
            checked={withOwner}
            onChange={(e) => setWithOwner(e.target.checked)}
          />
          <label htmlFor={ownerToggleId}>{t("admin.create.owner_toggle")}</label>
        </div>
        {withOwner ? (
          <>
            <Field
              label={t("admin.create.owner_email")}
              type="email"
              value={ownerEmail}
              onChange={setOwnerEmail}
              autoComplete="off"
              error={errors.owner_email ? t(errors.owner_email) : null}
            />
            <Field
              label={t("admin.create.owner_name")}
              value={ownerName}
              onChange={setOwnerName}
              autoComplete="off"
              error={errors.owner_full_name ? t(errors.owner_full_name) : null}
            />
            <InviteLanguage value={ownerLanguage} onChange={setOwnerLanguage} />
          </>
        ) : null}
        <button type="submit" className="auth-primary" disabled={busy}>
          {t("admin.create.submit")}
        </button>
      </form>
    </>
  );
}
