import { useEffect, useState } from "react";
import { Link } from "react-router";
import { approvalsApi } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import { TwoStepLink, useSession } from "@menuly/dashboard-shell";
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

export function RestaurantHome() {
  const t = useT();
  const restaurant = useRestaurant();
  const { session } = useSession();
  const held =
    session.memberships.find((m) => m.restaurant_id === restaurant.id)?.capabilities ?? [];
  const base = `/r/${restaurant.id}`;
  const approves = held.includes("content.approve");
  const waiting = useWaitingReviews(restaurant.id, approves);
  return (
    <>
      <h1>{restaurant.display_name}</h1>
      {restaurant.dashboard_access === "read_only" ? (
        <p role="status" className="shell-notice">
          {t("restaurant.home.read_only")}
        </p>
      ) : null}
      <dl className="shell-details">
        <dt>{t("restaurant.home.address")}</dt>
        <dd>
          <a href={restaurant.public_url}>{restaurant.public_url}</a>
        </dd>
        <dt>{t("restaurant.home.status")}</dt>
        <dd>{t(`restaurant.status.${restaurant.status}`)}</dd>
      </dl>
      <nav aria-label={t("menu.title")}>
        <ul className="shell-links">
          <li>
            <Link to={`${base}/quick`}>{t("menu.link.quick")}</Link>
          </li>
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
      <TwoStepLink />
    </>
  );
}
