import { useEffect, useState } from "react";
import type { components } from "@menuly/api-client";
import { formatIst, formatRupees } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { outcome } from "@menuly/dashboard-shell";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";

type Notice = components["schemas"]["Notice"];

// The stored values of a change that are shown in words.
const VALUES = new Set([
  "available",
  "unavailable",
  "visible",
  "hidden",
  "hide",
  "show_as_unavailable",
  "inclusive",
  "exclusive",
  "not_specified",
  "on",
  "off",
  "staff_first",
  "kitchen",
]);

// The changes named by what was done, more exactly than their kind says.
const FIELDS = new Set([
  "created",
  "archived",
  "category",
  "category_order",
  "item_order",
  "name",
  "ordering",
  "order_route",
  "kitchen_locale",
  "tables",
  "search_indexable",
]);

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
  // A price list is its amounts in paise, joined by commas.
  const inWords = ({ kind, detail }: Notice, v: string) => {
    // Only here is "hi" a language: elsewhere it may be a dish's name.
    if (detail.fields?.[0] === "kitchen_locale") return t(`language.name.${v}` as MessageKey);
    if (kind === "price") {
      return v
        .split(",")
        .map((paise) => formatRupees(Number(paise)))
        .join(", ");
    }
    return VALUES.has(v) ? t(`notices.value.${v}` as MessageKey) : v;
  };
  const whatChanged = (n: Notice) => {
    const field = n.detail.fields?.[0];
    if (field !== undefined && FIELDS.has(field)) return t(`notices.field.${field}` as MessageKey);
    const kind = t(`notices.kind.${n.kind}` as MessageKey);
    return n.kind === "translation" && field !== undefined
      ? `${kind} (${t(`language.name.${field}` as MessageKey)})`
      : kind;
  };
  return (
    <>
      <ul className="review-list">
        {load.notices.slice(0, limit).map((n) => (
          <li key={n.id} className="review-list-item">
            <strong>
              {n.name ?? t(n.kind === "branding" ? "notices.restaurant" : "notices.whole_menu")}
            </strong>
            <span>{whatChanged(n)}</span>
            {n.detail.from !== undefined && n.detail.to !== undefined ? (
              <span>
                {t("notices.from_to", {
                  from: inWords(n, n.detail.from),
                  to: inWords(n, n.detail.to),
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
            {n.asked_via ? (
              <span className="auth-hint">
                {t("notices.via", { via: t(`change_request.via.${n.asked_via}` as MessageKey) })}
              </span>
            ) : null}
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
