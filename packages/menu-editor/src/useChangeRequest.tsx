import { useCallback, useEffect, useRef, useState } from "react";
import type { FormEvent, ReactNode } from "react";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, useAuth } from "@menuly/auth-ui";
import { formatIst, istToIso } from "@menuly/approvals";
import { outcome, useReadOnly } from "@menuly/dashboard-shell";
import type { components } from "@menuly/api-client";
import type { Menu, MenuApiKind } from "./menuApi";
import { FileField, uploading } from "./FileField";
import type { Pick } from "./FileField";

type ChangeRecord = components["schemas"]["ChangeRequestRecord"];
type Via = ChangeRecord["asked_via"];

const VIA: Via[] = ["phone", "whatsapp", "email", "in_person"];

export interface ChangeRequestState {
  // Changes are refused now; hiding still works (D-107).
  locked: boolean;
  // The request the team's changes name, or null when none is needed.
  requestId: string | null;
  bar: ReactNode;
}

// Where the restaurant's onboarding stands decides whether the Menuly team may change the
// menu: freely while it is prepared, not while an approval waits, and after it only on a
// recorded request of the restaurant (D-144). The restaurant's own screens have none of this.
export function useChangeRequest(
  api: MenuApiKind,
  rid: string,
  onboarding: Menu["onboarding"] | undefined,
): ChangeRequestState {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const readOnly = useReadOnly();
  const needed = api === "admin" && onboarding === "ended";
  const [load, setLoad] = useState<
    { status: "loading" } | { status: "error" } | { status: "ready"; current: ChangeRecord | null }
  >({ status: "loading" });
  const [adding, setAdding] = useState(false);
  const [tick, setTick] = useState(0);
  const retry = useCallback(() => {
    setLoad({ status: "loading" });
    setTick((n) => n + 1);
  }, []);

  useEffect(() => {
    if (!needed) return;
    let live = true;
    client
      .GET("/api/admin/restaurants/{rid}/change-requests/current", { params: { path: { rid } } })
      .then(outcome)
      .then(
        (result) => {
          if (!live) return;
          if (result.ok && result.data) {
            const now = Date.now();
            const current =
              result.data.change_requests.find((r) => Date.parse(r.expires_at) > now) ?? null;
            setLoad({ status: "ready", current });
          } else setLoad({ status: "error" });
        },
        () => {
          if (live) setLoad({ status: "error" });
        },
      );
    return () => {
      live = false;
    };
  }, [client, rid, needed, tick]);

  // The restaurant's own screens offer no Save while it is read-only.
  if (api === "restaurant" && readOnly) return { locked: true, requestId: null, bar: null };
  if (api === "admin" && onboarding === "waiting") {
    return {
      locked: true,
      requestId: null,
      bar: <p className="auth-hint">{t("change_request.waiting")}</p>,
    };
  }
  if (!needed) return { locked: false, requestId: null, bar: null };

  const current = load.status === "ready" ? load.current : null;
  let body: ReactNode;
  if (load.status === "loading") body = <p role="status">{t("common.loading")}</p>;
  else if (load.status === "error") {
    body = (
      <>
        <p role="alert" className="auth-error">
          {t("change_request.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  } else if (current && !adding) {
    body = (
      <>
        <p>
          {t("change_request.current", {
            name: current.asked_by,
            until: formatIst(current.expires_at, locale, true),
          })}
        </p>
        <button type="button" className="auth-link-button" onClick={() => setAdding(true)}>
          {t("change_request.new")}
        </button>
      </>
    );
  } else {
    body = (
      <>
        {current ? null : <p>{t("change_request.locked")}</p>}
        <RequestForm
          rid={rid}
          onRecorded={(record) => {
            setAdding(false);
            setLoad({ status: "ready", current: record });
          }}
        />
      </>
    );
  }
  return {
    locked: current === null,
    requestId: current?.id ?? null,
    bar: (
      <section className="shell-panel" aria-label={t("change_request.title")}>
        <h3>{t("change_request.title")}</h3>
        {body}
      </section>
    ),
  };
}

function RequestForm({
  rid,
  onRecorded,
}: {
  rid: string;
  onRecorded: (record: ChangeRecord) => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const [askedBy, setAskedBy] = useState("");
  const [via, setVia] = useState<Via>("phone");
  const [when, setWhen] = useState("");
  const [note, setNote] = useState("");
  const [screenshot, setScreenshot] = useState<Pick | null>(null);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  // What the server holds against the screenshot.
  const [refused, setRefused] = useState<MessageKey | null>(null);
  const input = useRef<HTMLInputElement>(null);
  // Messages about the screenshot end with that file.
  const [messagesFor, setMessagesFor] = useState(screenshot?.id);
  if (screenshot?.id !== messagesFor) {
    setMessagesFor(screenshot?.id);
    setRefused(null);
    if (problem === "photo.error.failed_pick") setProblem(null);
  }
  useEffect(() => {
    if (refused) input.current?.focus();
  }, [refused]);

  async function record(event: FormEvent) {
    event.preventDefault();
    const askedAt = istToIso(when);
    if (screenshot?.status === "failed") {
      setProblem("photo.error.failed_pick");
      input.current?.focus();
      return;
    }
    if (askedBy.trim() === "" || (note.trim() === "" && !screenshot) || askedAt === null) {
      setProblem("change_request.error.incomplete");
      return;
    }
    setBusy(true);
    setProblem(null);
    setRefused(null);
    try {
      const result = outcome(
        await client.POST("/api/admin/restaurants/{rid}/change-requests", {
          params: { path: { rid } },
          body: {
            asked_by: askedBy.trim(),
            asked_via: via,
            asked_at: askedAt,
            note: note.trim(),
            ...(screenshot?.asset ? { screenshot_asset_id: screenshot.asset } : {}),
          },
        }),
      );
      if (result.ok && result.data) onRecorded(result.data);
      else if (result.status === 422 && result.errors?.["screenshot_asset_id"]) {
        setRefused("photo.error.not_ready");
      } else {
        setProblem(result.status === 422 ? "change_request.error.invalid" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="menu-name-form" onSubmit={(event) => void record(event)} noValidate>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      <Field
        label={t("change_request.asked_by")}
        value={askedBy}
        onChange={setAskedBy}
        autoComplete="off"
        maxLength={100}
      />
      <div className="auth-field">
        <label htmlFor="change-request-via">{t("change_request.via")}</label>
        <select id="change-request-via" value={via} onChange={(e) => setVia(e.target.value as Via)}>
          {VIA.map((v) => (
            <option key={v} value={v}>
              {t(`change_request.via.${v}` as MessageKey)}
            </option>
          ))}
        </select>
      </div>
      <div className="auth-field">
        <label htmlFor="change-request-when">{t("change_request.when")}</label>
        <input
          id="change-request-when"
          type="datetime-local"
          value={when}
          onChange={(e) => setWhen(e.target.value)}
        />
      </div>
      <Field
        label={t("change_request.note")}
        value={note}
        onChange={setNote}
        autoComplete="off"
        maxLength={2000}
      />
      <p className="auth-hint">{t("change_request.proof_hint")}</p>
      <FileField
        api="admin"
        rid={rid}
        target="proof"
        label={t("change_request.screenshot")}
        pick={screenshot}
        onPick={setScreenshot}
        error={refused ? t(refused) : null}
        inputRef={input}
      />
      {screenshot ? (
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            input.current?.focus();
            setScreenshot(null);
          }}
        >
          {t("photo.discard")}
        </button>
      ) : null}
      {uploading(screenshot) ? <p className="auth-hint">{t("photo.wait")}</p> : null}
      <button type="submit" className="auth-primary" disabled={busy || uploading(screenshot)}>
        {t("change_request.record")}
      </button>
    </form>
  );
}
