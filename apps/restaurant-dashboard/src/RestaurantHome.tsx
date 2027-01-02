import { useEffect, useState } from "react";
import { Link } from "react-router";
import { approvalsApi } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { MenuState } from "@menuly/publishing";
import { useT } from "@menuly/i18n";
import { TwoStepLink, useReadOnly, useSession } from "@menuly/dashboard-shell";
import { Notices } from "./Notices";
import { useRestaurant } from "./RestaurantRoute";

// The number of items waiting for a decision in the requests the Menuly team sent, for a person
// who may decide. Fetched only with `content.approve` (Staff make no request); a failed read
// shows no count, never an error (the Reviews screen has its own error state).
function useWaitingReviews(rid: string, enabled: boolean): number | null {
  const { client } = useAuth();
  const [waiting, setWaiting] = useState<number | null>(null);
  useEffect(() => {
    if (!enabled) return;
    let live = true;
    approvalsApi(client, "restaurant", rid)
      .list()
      .then(
        (result) => {
          if (!live || !result.ok || !result.data) return;
          setWaiting(
            result.data.review_requests
              .filter((r) => r.state === "sent_to_owner")
              .reduce((sum, r) => sum + r.pending_count, 0),
          );
        },
        () => undefined,
      );
    return () => {
      live = false;
    };
  }, [client, rid, enabled]);
  return waiting;
}

// What waits for the restaurant: the menu's first approval and unconfirmed diet details. A
// failed read shows nothing; each screen has its own error state. Whether the approval waits is
// read from the menu: reading the approval itself records that the restaurant looked at it.
function useAttention(rid: string, approves: boolean, confirms: boolean) {
  const { client } = useAuth();
  const [approval, setApproval] = useState(false);
  const [details, setDetails] = useState(0);
  useEffect(() => {
    let live = true;
    const params = { params: { path: { rid } } };
    if (approves) {
      client.GET("/api/restaurants/{rid}/menu", params).then(
        ({ data }) => {
          if (live) setApproval(data?.onboarding === "waiting");
        },
        () => undefined,
      );
    }
    if (confirms) {
      client.GET("/api/restaurants/{rid}/dietary-confirmations", params).then(
        ({ data }) => {
          if (live) setDetails(data?.waiting.length ?? 0);
        },
        () => undefined,
      );
    }
    return () => {
      live = false;
    };
  }, [client, rid, approves, confirms]);
  return { approval, details };
}

export function RestaurantHome() {
  const t = useT();
  const restaurant = useRestaurant();
  const { session } = useSession();
  const held =
    session.memberships.find((m) => m.restaurant_id === restaurant.id)?.capabilities ?? [];
  const base = `/r/${restaurant.id}`;
  const approves = held.includes("content.approve");
  const readOnly = useReadOnly();
  const waiting = useWaitingReviews(restaurant.id, approves);
  const attention = useAttention(
    restaurant.id,
    approves && restaurant.status === "onboarding",
    held.includes("content.dietary_attributes.set"),
  );
  return (
    <>
      <h1>{restaurant.display_name}</h1>
      <MenuState
        rid={restaurant.id}
        publicUrl={restaurant.public_url}
        {...(approves ? { publishPath: `${base}/publish` } : {})}
      />
      {attention.approval ? (
        <p className="shell-notice">
          <Link to={`${base}/menu/approve`}>{t("dietary.approval_waiting")}</Link>
        </p>
      ) : null}
      {attention.details > 0 ? (
        <p className="shell-notice">
          {/* A read-only restaurant can confirm nothing, so it is not sent to the list. */}
          {readOnly ? (
            t("dietary.waiting_count", { n: String(attention.details) })
          ) : (
            <Link to={`${base}/dietary`}>
              {t("dietary.waiting_count", { n: String(attention.details) })}
            </Link>
          )}
        </p>
      ) : null}
      <dl className="shell-details">
        <dt>{t("restaurant.home.address")}</dt>
        <dd>
          <a href={restaurant.public_url}>{restaurant.public_url}</a>
          {held.includes("qr.download") ? (
            <>
              {" · "}
              <Link to={`${base}/qr`}>{t("qr.title")}</Link>
            </>
          ) : null}
        </dd>
        <dt>{t("restaurant.home.status")}</dt>
        <dd>{t(`restaurant.status.${restaurant.status}`)}</dd>
      </dl>
      <nav aria-label={t("menu.title")}>
        <ul className="shell-links">
          <li>
            <Link to={`${base}/quick`}>{t("menu.link.quick")}</Link>
          </li>
          {held.includes("menu.import") ? (
            <li>
              <Link to={`${base}/import`}>{t("menuImport.own.link")}</Link>
            </li>
          ) : null}
          {held.includes("content.draft.edit") ? (
            <li>
              <Link to={`${base}/menu`}>{t("menu.link.edit")}</Link>
            </li>
          ) : null}
          {held.includes("catalog.tax_display.update") ? (
            <li>
              <Link to={`${base}/menu/settings`}>{t("menu.link.settings")}</Link>
            </li>
          ) : null}
          {approves ? (
            <li>
              <Link to={`${base}/reviews`}>
                {waiting ? t("reviews.link_waiting", { n: String(waiting) }) : t("reviews.title")}
              </Link>
            </li>
          ) : null}
          {held.includes("translation.languages.select") ? (
            <li>
              <Link to={`${base}/languages`}>{t("languages.title")}</Link>
            </li>
          ) : null}
        </ul>
      </nav>
      {held.includes("audit.restaurant.view") ? (
        <section aria-labelledby="home-notices">
          <h2 id="home-notices">{t("notices.title")}</h2>
          <Notices rid={restaurant.id} limit={3} />
          <p>
            <Link to={`${base}/notices`}>{t("notices.link")}</Link>
          </p>
        </section>
      ) : null}
      <TwoStepLink />
    </>
  );
}
