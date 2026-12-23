import { useEffect, useState } from "react";
import type { components } from "@menuly/api-client";
import { formatIst, formatRupees } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { outcome } from "@menuly/dashboard-shell";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

type Notice = components["schemas"]["Notice"];

type Load =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ready"; notices: Notice[]; next: string | null };

// The changes the Menuly team made, newest first. `limit` shows only the latest ones, for the
// home page.
export function Notices({ rid, limit }: { rid: string; limit?: number }) {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let live = true;
    client
      .GET("/api/restaurants/{rid}/notices", {
        params: { path: { rid }, query: cursor ? { cursor } : {} },
      })
      .then(outcome)
      .then(
        (result) => {
          if (!live) return;
          if (!result.ok || !result.data) {
            setLoad({ status: "error" });
            return;
          }
          const { notices, next_cursor } = result.data;
          setLoad((was) => ({
            status: "ready",
            notices: cursor && was.status === "ready" ? [...was.notices, ...notices] : notices,
            next: next_cursor,
          }));
        },
        () => {
          if (live) setLoad({ status: "error" });
        },
      );
    return () => {
      live = false;
    };
  }, [client, rid, cursor, tick]);

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("notices.load_failed")}
        </p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setLoad({ status: "loading" });
            setCursor(undefined);
            setTick((n) => n + 1);
          }}
        >
          {t("common.retry")}
        </button>
      </>
    );
  }
  if (load.notices.length === 0) return <p>{t("notices.none")}</p>;
  const amount = (v: string) => (/^\d+$/.test(v) ? formatRupees(Number(v)) : v);
  return (
    <>
      <ul className="review-list">
        {load.notices.slice(0, limit).map((n) => (
          <li key={n.id} className="review-list-item">
            <strong>{n.name ?? t("notices.whole_menu")}</strong>
            <span>{t(`notices.kind.${n.kind}` as MessageKey)}</span>
            {n.detail.from !== undefined && n.detail.to !== undefined ? (
              <span>
                {t("notices.from_to", {
                  from: n.kind === "price" ? amount(n.detail.from) : n.detail.from,
                  to: n.kind === "price" ? amount(n.detail.to) : n.detail.to,
                })}
              </span>
            ) : null}
            <span className="auth-hint">
              {n.asked_by && n.asked_at
                ? t("notices.asked", {
                    name: n.asked_by,
                    when: formatIst(n.asked_at, locale, true),
                  })
                : t("notices.no_request")}
            </span>
            <span className="auth-hint">{formatIst(n.made_at, locale, true)}</span>
          </li>
        ))}
      </ul>
      {limit === undefined && load.next ? (
        <button
          type="button"
          className="auth-link-button"
          onClick={() => setCursor(load.next ?? undefined)}
        >
          {t("notices.more")}
        </button>
      ) : null}
    </>
  );
}
