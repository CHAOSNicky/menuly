import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { approvalsApi } from "./approvalsApi";
import type { ReviewApiKind, ReviewRequestSummary } from "./approvalsApi";
import { formatIst } from "./format";

type Load =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ready"; requests: ReviewRequestSummary[] };

// The review requests sent to the restaurant, latest first. `reviewPath` gives the route of one.
export function ReviewList({
  api,
  rid,
  reviewPath,
}: {
  api: ReviewApiKind;
  rid: string;
  reviewPath: (id: string) => string;
}) {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let current = true;
    approvalsApi(client, api, rid)
      .list()
      .then(
        (result) => {
          if (!current) return;
          setLoad(
            result.ok && result.data
              ? { status: "ready", requests: result.data.review_requests }
              : { status: "error" },
          );
        },
        () => {
          if (current) setLoad({ status: "error" });
        },
      );
    return () => {
      current = false;
    };
  }, [client, api, rid, tick]);

  const retry = useCallback(() => {
    setLoad({ status: "loading" });
    setTick((n) => n + 1);
  }, []);

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("reviews.list.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  }
  if (load.requests.length === 0) return <p>{t("reviews.list.empty")}</p>;
  return (
    <ul className="review-list">
      {load.requests.map((r) => (
        <li key={r.id} className="review-list-item">
          <Link to={reviewPath(r.id)}>{r.title}</Link>
          {r.locale ? <span className="menu-badge">{t(`language.name.${r.locale}`)}</span> : null}
          <span className="menu-badge">{t(`review.state.${r.state}` as MessageKey)}</span>
          {r.pending_count > 0 ? (
            <span>{t("reviews.list.waiting", { n: String(r.pending_count) })}</span>
          ) : null}
          {r.sent_at ? (
            <span className="auth-hint">
              {t("reviews.list.sent", { date: formatIst(r.sent_at, locale, true) })}
            </span>
          ) : null}
        </li>
      ))}
    </ul>
  );
}
