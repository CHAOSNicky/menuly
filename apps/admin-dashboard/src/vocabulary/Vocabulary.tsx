import { useCallback, useState } from "react";
import type { components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { approveVocabulary, getVocabulary } from "../adminApi";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";

type Term = components["schemas"]["VocabularyTerm"];
type Locale = keyof Term["labels"];

const LOCALES: Locale[] = ["kn", "hi", "ta"];
const KINDS: Term["kind"][] = [
  "dietary",
  "dietary_attribute",
  "allergen",
  "price_label",
  "taste_tag",
  "featured_type",
  "cooking_request",
];
const LABEL_ERRORS: Record<string, MessageKey> = {
  label_required: "vocabulary.error.label_required",
  text_too_long: "vocabulary.error.text_too_long",
  text_invalid: "translation.error.text_invalid",
  wrong_script: "translation.error.wrong_script",
};

const keyOf = (locale: Locale, t: Term) => `${locale}:${t.kind}:${t.code}`;

// The platform's fixed public words in one language at a time (D-114). A label is public only
// once approved; an edit stays here until it is approved. Needs `platform.settings.manage`.
export function Vocabulary() {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(() => getVocabulary(client), [client]);
  const { state: load, reload, retry } = useLoad(fetcher);
  const [locale, setLocale] = useState<Locale>("kn");
  // What was typed and not yet approved, by keyOf.
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [errors, setErrors] = useState<Record<string, MessageKey>>({});
  const [notice, setNotice] = useState<{ kind: "ok" | "error"; message: MessageKey } | null>(null);
  const [busy, setBusy] = useState(false);

  const terms = load.status === "ready" ? load.data.terms : [];
  const valueOf = (term: Term) => typed[keyOf(locale, term)] ?? term.labels[locale].text;
  const needsApproval = (term: Term) =>
    !term.labels[locale].approved || valueOf(term) !== term.labels[locale].text;
  const waiting = terms.filter(needsApproval);

  async function approve(list: Term[]) {
    setNotice(null);
    setErrors({});
    setBusy(true);
    try {
      const result = await approveVocabulary(
        client,
        locale,
        list.map((term) => ({
          kind: term.kind,
          code: term.code,
          seen: term.labels[locale].text,
          label: valueOf(term),
        })),
      );
      if (result.ok) {
        const done = new Set(list.map((term) => keyOf(locale, term)));
        setTyped((old) =>
          Object.fromEntries(Object.entries(old).filter(([key]) => !done.has(key))),
        );
        setNotice({ kind: "ok", message: "vocabulary.approved" });
        reload();
        return;
      }
      if (result.status === 409) {
        setNotice({ kind: "error", message: "vocabulary.changed" });
        reload();
        return;
      }
      const next: Record<string, MessageKey> = {};
      for (const [field, code] of Object.entries(result.errors ?? {})) {
        const m = /^labels\[(\d+)\]/.exec(field);
        const term = m ? list[Number(m[1])] : undefined;
        const message = LABEL_ERRORS[code];
        if (term && message) next[keyOf(locale, term)] = message;
      }
      setErrors(next);
      if (Object.keys(next).length === 0) {
        setNotice({ kind: "error", message: "auth.error.generic" });
      }
    } catch {
      setNotice({ kind: "error", message: "auth.error.generic" });
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <h1>{t("vocabulary.title")}</h1>
      <p className="auth-hint">{t("vocabulary.intro")}</p>
      <div className="shell-filters" role="group" aria-label={t("vocabulary.language")}>
        {LOCALES.map((l) => (
          <button
            key={l}
            type="button"
            className="auth-link-button"
            aria-pressed={l === locale}
            onClick={() => {
              setLocale(l);
              setNotice(null);
            }}
          >
            {t(`language.name.${l}`)}
          </button>
        ))}
      </div>
      {notice ? (
        <p
          role={notice.kind === "error" ? "alert" : "status"}
          className={notice.kind === "error" ? "auth-error" : undefined}
        >
          {t(notice.message)}
        </p>
      ) : null}
      {load.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {load.status === "error" ? (
        <LoadError message="vocabulary.load_failed" onRetry={retry} />
      ) : null}
      {load.status === "ready" && terms.length === 0 ? <p>{t("vocabulary.empty")}</p> : null}
      {waiting.length > 0 ? (
        <button
          type="button"
          className="auth-primary"
          disabled={busy}
          onClick={() => void approve(waiting)}
        >
          {t("vocabulary.approve_all", { n: String(waiting.length) })}
        </button>
      ) : null}
      {KINDS.map((kind) => {
        const group = terms.filter((term) => term.kind === kind);
        if (group.length === 0) return null;
        return (
          <section key={kind}>
            <h2>{t(`vocabulary.kind.${kind}`)}</h2>
            <ul className="review-list">
              {group.map((term) => {
                const key = keyOf(locale, term);
                const id = `vocab-${term.kind}-${term.code}`;
                const stored = term.labels[locale];
                const error = errors[key];
                return (
                  <li key={key} className="review-list-item">
                    <div className="auth-field">
                      <label htmlFor={id} lang="en">
                        {term.english}
                      </label>
                      <input
                        id={id}
                        lang={locale}
                        value={valueOf(term)}
                        aria-invalid={error ? true : undefined}
                        aria-describedby={error ? `${id}-error` : undefined}
                        onChange={(e) => setTyped((old) => ({ ...old, [key]: e.target.value }))}
                      />
                      {error ? (
                        <p id={`${id}-error`} role="alert" className="auth-error">
                          {t(error)}
                        </p>
                      ) : null}
                    </div>
                    {typed[key] !== undefined && typed[key] !== stored.text ? (
                      <span className="auth-hint">
                        {t("vocabulary.saved_now", { label: stored.text })}
                      </span>
                    ) : null}
                    {!stored.approved ? (
                      <span className="menu-badge">{t("vocabulary.not_approved")}</span>
                    ) : null}
                    {needsApproval(term) ? (
                      <button
                        type="button"
                        className="auth-link-button"
                        disabled={busy}
                        aria-label={t("vocabulary.approve_one", { term: term.english })}
                        onClick={() => void approve([term])}
                      >
                        {t("vocabulary.approve")}
                      </button>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          </section>
        );
      })}
    </>
  );
}
