import { useId, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, FormError, useAuth } from "@menuly/auth-ui";
import { changeSlug } from "../adminApi";
import type { RestaurantDetail } from "../adminApi";

const SLUG_ERRORS: Record<string, MessageKey> = {
  slug_invalid: "admin.error.slug_invalid",
  slug_reserved: "admin.error.slug_reserved",
  slug_taken: "admin.error.slug_taken",
  slug_unchanged: "admin.error.slug_unchanged",
};

// The address `https://{slug}.<domain>` with another slug, from the one the API gave.
function addressWith(publicUrl: string, from: string, to: string): string {
  const url = new URL(publicUrl);
  if (url.hostname.startsWith(`${from}.`)) url.hostname = to + url.hostname.slice(from.length);
  return url.origin;
}

// The address of the restaurant, its former addresses, and the slug change with a
// confirmation that names both hosts (D-02: the old one redirects forever, never reused).
export function SlugSection({
  restaurant,
  canChange,
  onChanged,
}: {
  restaurant: RestaurantDetail;
  canChange: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [slug, setSlug] = useState("");
  const [confirming, setConfirming] = useState<string | null>(null);
  const [fieldError, setFieldError] = useState<MessageKey | null>(null);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);
  const titleId = useId();

  function ask(event: FormEvent) {
    event.preventDefault();
    const next = slug.trim().toLowerCase();
    setDone(false);
    setProblem(null);
    if (next === "") {
      setFieldError("admin.error.slug_invalid");
      return;
    }
    setFieldError(null);
    setConfirming(next);
  }

  async function confirm(next: string) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await changeSlug(client, restaurant.id, next, restaurant.version);
      if (result.ok) {
        setConfirming(null);
        setSlug("");
        setDone(true);
        onChanged();
      } else if (result.status === 422 && result.errors?.slug) {
        setConfirming(null);
        setFieldError(SLUG_ERRORS[result.errors.slug] ?? "auth.error.generic");
      } else if (result.status === 409) {
        setConfirming(null);
        setProblem("admin.detail.version_conflict");
        onChanged();
      } else {
        setConfirming(null);
        setProblem(result.status === 403 ? "members.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setConfirming(null);
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby={`${titleId}-h`}>
      <h2 id={`${titleId}-h`}>{t("admin.slug.title")}</h2>
      <dl className="shell-details">
        <dt>{t("admin.slug.current")}</dt>
        <dd>
          <a href={restaurant.public_url}>{restaurant.public_url}</a>
        </dd>
      </dl>
      <h3>{t("admin.slug.history")}</h3>
      {restaurant.slug_history.length === 0 ? (
        <p>{t("admin.slug.history_empty")}</p>
      ) : (
        <ul className="shell-list">
          {restaurant.slug_history.map((h) => (
            <li key={h.slug}>
              <code>{h.slug}</code>{" "}
              <span>{t("admin.slug.retired", { date: h.retired_at.slice(0, 10) })}</span>
            </li>
          ))}
        </ul>
      )}
      {canChange ? (
        <form className="shell-panel" onSubmit={ask} noValidate>
          <FormError error={problem} />
          {done ? (
            <p role="status" className="shell-ok">
              {t("admin.slug.changed")}
            </p>
          ) : null}
          <Field
            label={t("admin.slug.new")}
            value={slug}
            onChange={setSlug}
            autoComplete="off"
            hint={t("admin.create.slug_hint")}
            error={fieldError ? t(fieldError) : null}
          />
          <button type="submit" className="auth-primary" disabled={busy}>
            {t("admin.slug.change")}
          </button>
          {confirming !== null ? (
            <div role="alertdialog" aria-labelledby={titleId} className="shell-confirm">
              <h3 id={titleId}>{t("admin.slug.confirm.title")}</h3>
              <p>
                {t("admin.slug.confirm.body", {
                  from: addressWith(restaurant.public_url, restaurant.slug, restaurant.slug),
                  to: addressWith(restaurant.public_url, restaurant.slug, confirming),
                })}
              </p>
              <button
                type="button"
                className="auth-primary"
                disabled={busy}
                onClick={() => void confirm(confirming)}
              >
                {t("admin.slug.confirm.yes")}
              </button>
              <button
                type="button"
                className="auth-link-button"
                onClick={() => setConfirming(null)}
              >
                {t("members.remove.cancel")}
              </button>
            </div>
          ) : null}
        </form>
      ) : null}
    </section>
  );
}
