import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { useT } from "@menuly/i18n";
import { MenuPreview } from "@menuly/branding";
import { ItemForm, MenuScreen, MenuSettings, PhotosScreen, QuickScreen } from "@menuly/menu-editor";

// The menu screens of the Menuly team (T7), under /restaurants/:rid. Each route's capability
// is in the route table; the screens show only the controls the person's capabilities allow.
function Back({ rid }: { rid: string }) {
  const t = useT();
  return (
    <p>
      <Link to={`/restaurants/${rid}`}>{t("admin.detail.back_to_restaurant")}</Link>
    </p>
  );
}

export function AdminMenuRoute() {
  const { rid = "" } = useParams();
  return (
    <>
      <Back rid={rid} />
      <MenuScreen
        key={rid}
        rid={rid}
        api="admin"
        itemPath={(iid) => `/restaurants/${rid}/menu/items/${iid}`}
        aside={(round) => <MenuPreview rid={rid} api="admin" round={round} />}
      />
    </>
  );
}

// `/menu/items/new` (the category comes in `?category=`) and `/menu/items/:iid`.
export function AdminItemRoute() {
  const { rid = "", iid } = useParams();
  const [search] = useSearchParams();
  const navigate = useNavigate();
  const category = search.get("category") ?? undefined;
  return (
    <>
      <Back rid={rid} />
      <ItemForm
        key={`${rid}-${iid ?? "new"}`}
        rid={rid}
        api="admin"
        backTo={`/restaurants/${rid}/menu`}
        onSaved={() => void navigate(`/restaurants/${rid}/menu`)}
        {...(iid !== undefined ? { itemId: iid } : {})}
        {...(category !== undefined ? { categoryId: category } : {})}
      />
    </>
  );
}

export function AdminPhotosRoute() {
  const { rid = "" } = useParams();
  return (
    <>
      <Back rid={rid} />
      <PhotosScreen key={rid} rid={rid} api="admin" />
    </>
  );
}

export function AdminQuickRoute() {
  const { rid = "" } = useParams();
  return (
    <>
      <Back rid={rid} />
      <QuickScreen key={rid} rid={rid} api="admin" />
    </>
  );
}

export function AdminSettingsRoute() {
  const { rid = "" } = useParams();
  return (
    <>
      <Back rid={rid} />
      <MenuSettings key={rid} rid={rid} api="admin" />
    </>
  );
}
