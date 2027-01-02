import { useCallback, useState } from "react";
import { Link, useParams } from "react-router";
import { useT } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { MembersPanel, RoleSwitches, useSession } from "@menuly/dashboard-shell";
import { DietaryConfirm } from "@menuly/menu-editor";
import { QrCode, RestaurantStanding, VersionsSection } from "@menuly/publishing";
import { getRestaurant } from "../adminApi";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";
import { ContactsSection } from "./ContactsSection";
import { DetailsSection } from "./DetailsSection";
import { OrderingSection } from "./OrderingSection";
import { OwnerSection } from "./OwnerSection";
import { SendMenu } from "./SendMenu";
import { SlugSection } from "./SlugSection";

// One restaurant for the team: details, address, contacts, Owner and members. Every section
// shows only what the user's capabilities allow; the server checks each request.
export function RestaurantDetailPage() {
  const { rid = "" } = useParams();
  return <OpenRestaurant key={rid} rid={rid} />;
}

function OpenRestaurant({ rid }: { rid: string }) {
  const t = useT();
  const { client } = useAuth();
  const { session } = useSession();
  const caps = session.internal_capabilities;
  const fetcher = useCallback(() => getRestaurant(client, rid), [client, rid]);
  const { state, reload, retry } = useLoad(fetcher);
  // Bumped when the Owner changes, so the member list below reads again.
  const [members, setMembers] = useState(0);

  if (state.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (state.status === "error") {
    return (
      <>
        <LoadError message="admin.detail.load_failed" onRetry={retry} />
        <p>
          <Link to="/restaurants">{t("admin.detail.back")}</Link>
        </p>
      </>
    );
  }
  const restaurant = state.data;
  const canManageMembers = caps.includes("restaurants.members.manage");
  const canInvite = caps.includes("restaurants.create");
  return (
    <>
      <p>
        <Link to="/restaurants">{t("admin.detail.back")}</Link>
      </p>
      <h1>{restaurant.display_name}</h1>
      <nav aria-label={t("menu.title")}>
        <ul className="shell-links">
          <li>
            <Link to={`/restaurants/${restaurant.id}/quick`}>{t("menu.link.quick")}</Link>
          </li>
          {caps.includes("restaurants.draft.edit") ? (
            <li>
              <Link to={`/restaurants/${restaurant.id}/menu`}>{t("menu.link.edit")}</Link>
            </li>
          ) : null}
          {caps.includes("restaurants.photos.upload") &&
          caps.includes("restaurants.photos.rights_record") ? (
            <li>
              <Link to={`/restaurants/${restaurant.id}/photos`}>{t("photo.page.title")}</Link>
            </li>
          ) : null}
          {caps.includes("restaurants.branding.prepare") ? (
            <li>
              <Link to={`/restaurants/${restaurant.id}/branding`}>{t("branding.title")}</Link>
            </li>
          ) : null}
          <li>
            <Link to={`/restaurants/${restaurant.id}/preview`}>{t("branding.nav_preview")}</Link>
          </li>
          {caps.includes("restaurants.draft.edit") ? (
            <li>
              <Link to={`/restaurants/${restaurant.id}/import`}>{t("menuImport.link")}</Link>
            </li>
          ) : null}
          {caps.includes("review.request.send") ? (
            <li>
              <Link to={`/restaurants/${restaurant.id}/reviews`}>
                {t("reviews.restaurant.link")}
              </Link>
            </li>
          ) : null}
          <li>
            <Link to={`/restaurants/${restaurant.id}/languages`}>{t("languages.title")}</Link>
          </li>
          <li>
            <Link to={`/restaurants/${restaurant.id}/menu/settings`}>
              {t("menu.link.settings")}
            </Link>
          </li>
        </ul>
      </nav>
      {caps.includes("review.request.send") ? <SendMenu rid={restaurant.id} /> : null}
      {caps.includes("billing.records.view") ? (
        <RestaurantStanding
          rid={restaurant.id}
          name={restaurant.display_name}
          test={restaurant.kind === "test"}
          churned={restaurant.status === "churned"}
          capabilities={caps}
          onChanged={reload}
        />
      ) : null}
      {caps.includes("publishing.rollback") ? <VersionsSection rid={restaurant.id} /> : null}
      {caps.includes("restaurants.access_all") ? (
        <section aria-labelledby="qr-heading">
          <h2 id="qr-heading">{t("qr.title")}</h2>
          <QrCode
            api="admin"
            rid={restaurant.id}
            live={restaurant.status !== "onboarding"}
            menuUrl={restaurant.public_url}
          />
        </section>
      ) : null}
      {caps.includes("restaurants.dietary_attributes.set") ? (
        <section aria-labelledby="dietary-heading">
          <h2 id="dietary-heading">{t("dietary.title")}</h2>
          <DietaryConfirm api="admin" rid={restaurant.id} />
        </section>
      ) : null}
      {caps.includes("restaurants.role_switches.manage") ? (
        <section aria-labelledby="switches-heading">
          <h2 id="switches-heading">{t("role_switches.title")}</h2>
          <RoleSwitches api="admin" rid={restaurant.id} />
        </section>
      ) : null}
      {caps.includes("restaurants.tables.manage") ? (
        <OrderingSection
          rid={restaurant.id}
          canSetRule={caps.includes("restaurants.cancel_rule.manage")}
        />
      ) : null}
      <DetailsSection restaurant={restaurant} canEdit={canInvite} onChanged={reload} />
      <SlugSection
        restaurant={restaurant}
        canChange={caps.includes("tenancy.slug.change")}
        onChanged={reload}
      />
      <ContactsSection rid={restaurant.id} canEdit={caps.includes("restaurants.profile.edit")} />
      {canManageMembers ? (
        <>
          <OwnerSection
            rid={restaurant.id}
            canInvite={canInvite}
            onChanged={() => setMembers((n) => n + 1)}
          />
          <MembersPanel
            key={members}
            rid={restaurant.id}
            api="admin"
            canTransfer={caps.includes("members.ownership_transfer")}
          />
        </>
      ) : null}
    </>
  );
}
