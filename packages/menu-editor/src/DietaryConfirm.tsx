import { useEffect, useState } from "react";
import type { components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { istToIso } from "@menuly/approvals";
import { outcome, useReadOnly } from "@menuly/dashboard-shell";
import type { MenuApiKind } from "./menuApi";

type Waiting = components["schemas"]["DietaryWaiting"];
type Load = { status: "loading" } | { status: "error" } | { status: "ready"; waiting: Waiting[] };
type Member = { user_id: string; full_name: string };

// The server takes at most this many in one confirmation.
const BATCH = 300;

// The diet and allergen details of approved dishes that nobody confirmed (D-117). The Owner or a
// Manager confirms them in the app; the Menuly team records a confirmation given by phone or
// WhatsApp, naming who gave it.
export function DietaryConfirm({ api, rid }: { api: MenuApiKind; rid: string }) {
  const t = useT();
  const { client } = useAuth();
  const readOnly = useReadOnly() && api === "restaurant";
  const admin = api === "admin";
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [note, setNote] = useState<{ key: MessageKey; ok: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [members, setMembers] = useState<Member[]>([]);
  const [by, setBy] = useState("");
  const [via, setVia] = useState("phone");
  const [when, setWhen] = useState("");

  useEffect(() => {
    let live = true;
    const params = { params: { path: { rid } } };
    (admin
      ? client.GET("/api/admin/restaurants/{rid}/dietary-confirmations", params)
      : client.GET("/api/restaurants/{rid}/dietary-confirmations", params)
    )
      .then(outcome)
      .then(
        (result) => {
          if (!live) return;
          setLoad(
            result.ok && result.data
              ? { status: "ready", waiting: result.data.waiting }
              : { status: "error" },
          );
        },
        () => {
          if (live) setLoad({ status: "error" });
        },
      );
    return () => {
      live = false;
    };
  }, [client, admin, rid, tick]);

  useEffect(() => {
    if (!admin) return;
    let live = true;
    client
      .GET("/api/admin/restaurants/{rid}/members", { params: { path: { rid } } })
      .then(outcome)
      .then(
        (result) => {
          if (live && result.ok && result.data) {
            // Only an active Owner or Manager can confirm.
            setMembers(
              result.data.members
                .filter((m) => m.status === "active" && m.can_approve)
                .map((m) => ({ user_id: m.user_id, full_name: m.full_name })),
            );
          }
        },
        () => undefined,
      );
    return () => {
      live = false;
    };
  }, [client, admin, rid]);

  async function confirm(list: Waiting[]) {
    const versions = list
      .slice(0, BATCH)
      .map((w) => ({ revision_id: w.revision_id, content_sha256: w.content_sha256 }));
    const confirmedAt = istToIso(when);
    if (admin && (by === "" || confirmedAt === null)) {
      setNote({ key: "dietary.record_missing", ok: false });
      return;
    }
    setBusy(true);
    setNote(null);
    const path = { rid };
    try {
      const result = outcome(
        admin
          ? await client.POST("/api/admin/restaurants/{rid}/dietary-confirmations", {
              params: { path },
              body: {
                versions,
                confirmed_by: by,
                confirmed_via: via,
                confirmed_at: confirmedAt as string,
              },
            })
          : await client.POST("/api/restaurants/{rid}/dietary-confirmations", {
              params: { path },
              body: { versions },
            }),
      );
      if (result.ok) {
        setSelected({});
        setNote({ key: "dietary.confirmed", ok: true });
        setTick((n) => n + 1);
      } else if (result.status === 409) {
        setNote({ key: "dietary.changed", ok: false });
        setSelected({});
        setTick((n) => n + 1);
      } else {
        setNote({
          key: result.status === 403 ? "item.error.forbidden" : "auth.error.generic",
          ok: false,
        });
      }
    } catch {
      setNote({ key: "auth.error.generic", ok: false });
    } finally {
      setBusy(false);
    }
  }

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("dietary.load_failed")}
        </p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setLoad({ status: "loading" });
            setTick((n) => n + 1);
          }}
        >
          {t("common.retry")}
        </button>
      </>
    );
  }
  const chosen = load.waiting.filter((w) => selected[w.revision_id]);
  return (
    <>
      {note ? (
        <p role={note.ok ? "status" : "alert"} className={note.ok ? "shell-ok" : "auth-error"}>
          {t(note.key)}
        </p>
      ) : null}
      {load.waiting.length === 0 ? <p>{t("dietary.none")}</p> : null}
      {admin && load.waiting.length > 0 ? (
        <div className="shell-panel">
          <div className="auth-field">
            <label htmlFor="dietary-by">{t("dietary.by")}</label>
            <select id="dietary-by" value={by} onChange={(e) => setBy(e.target.value)}>
              <option value="" />
              {members.map((m) => (
                <option key={m.user_id} value={m.user_id}>
                  {m.full_name}
                </option>
              ))}
            </select>
          </div>
          <div className="auth-field">
            <label htmlFor="dietary-via">{t("dietary.how")}</label>
            <select id="dietary-via" value={via} onChange={(e) => setVia(e.target.value)}>
              <option value="phone">{t("dietary.how.phone")}</option>
              <option value="whatsapp">{t("dietary.how.whatsapp")}</option>
            </select>
          </div>
          <div className="auth-field">
            <label htmlFor="dietary-when">{t("dietary.when")}</label>
            <input
              id="dietary-when"
              type="datetime-local"
              value={when}
              onChange={(e) => setWhen(e.target.value)}
            />
          </div>
        </div>
      ) : null}
      <ul className="review-list">
        {load.waiting.map((w) => (
          <li key={w.revision_id} className="review-list-item">
            <h2>{w.name}</h2>
            <p>{detailsOf(w, t)}</p>
            {readOnly ? null : (
              <>
                <label className="menu-choice">
                  <input
                    type="checkbox"
                    checked={selected[w.revision_id] ?? false}
                    onChange={(e) =>
                      setSelected((s) => ({ ...s, [w.revision_id]: e.target.checked }))
                    }
                  />
                  {t("dietary.select", { name: w.name })}
                </label>
                <button
                  type="button"
                  className="auth-link-button"
                  disabled={busy}
                  onClick={() => void confirm([w])}
                >
                  {t("dietary.confirm_one", { name: w.name })}
                </button>
              </>
            )}
          </li>
        ))}
      </ul>
      {load.waiting.length > 0 && !readOnly ? (
        <div className="menu-actions">
          <button
            type="button"
            className="auth-primary"
            disabled={busy || chosen.length === 0}
            onClick={() => void confirm(chosen)}
          >
            {t("dietary.confirm_selected")}
          </button>
          <button
            type="button"
            className="auth-link-button"
            disabled={busy}
            onClick={() => void confirm(load.waiting)}
          >
            {t("dietary.confirm_all")}
          </button>
        </div>
      ) : null}
    </>
  );
}

function detailsOf(w: Waiting, t: ReturnType<typeof useT>): string {
  return [
    w.dietary_class ? t(`dietary.${w.dietary_class}` as MessageKey) : null,
    w.jain_friendly ? t("item.jain") : null,
    w.vegan ? t("item.vegan") : null,
    w.allergen_state === "contains"
      ? w.allergen_codes.map((c) => t(`allergen.${c}` as MessageKey)).join(", ")
      : t(`allergen.state.${w.allergen_state}` as MessageKey),
  ]
    .filter(Boolean)
    .join(" · ");
}
