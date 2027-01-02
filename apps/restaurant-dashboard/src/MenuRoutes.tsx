import { useNavigate, useParams, useSearchParams } from "react-router";
import { MenuPreview } from "@menuly/branding";
import { useSession } from "@menuly/dashboard-shell";
import { ItemForm, MenuScreen, MenuSettings, PhotosScreen, QuickScreen } from "@menuly/menu-editor";
import { useRestaurant } from "./RestaurantRoute";

// The menu screens of the restaurant dashboard (T7). Each route's capability is in the
// route table; the screens show only the controls the person's capabilities allow.
export function MenuRoute() {
  const restaurant = useRestaurant();
  const { session } = useSession();
  const mayUpload = session.memberships
    .find((m) => m.restaurant_id === restaurant.id)
    ?.capabilities.includes("menu.import");
  return (
    <MenuScreen
      rid={restaurant.id}
      api="restaurant"
      itemPath={(iid) => `/r/${restaurant.id}/menu/items/${iid}`}
      {...(mayUpload ? { uploadPath: `/r/${restaurant.id}/import` } : {})}
      aside={(round) => <MenuPreview rid={restaurant.id} api="restaurant" round={round} />}
    />
  );
}

// `/menu/items/new` (the category comes in `?category=`) and `/menu/items/:iid`.
export function ItemRoute() {
  const restaurant = useRestaurant();
  const { iid } = useParams();
  const [search] = useSearchParams();
  const navigate = useNavigate();
  const category = search.get("category") ?? undefined;
  return (
    <ItemForm
      key={iid ?? "new"}
      rid={restaurant.id}
      api="restaurant"
      backTo={`/r/${restaurant.id}/menu`}
      onSaved={() => void navigate(`/r/${restaurant.id}/menu`)}
      {...(iid !== undefined ? { itemId: iid } : {})}
      {...(category !== undefined ? { categoryId: category } : {})}
    />
  );
}

export function PhotosRoute() {
  return <PhotosScreen rid={useRestaurant().id} api="restaurant" />;
}

export function QuickRoute() {
  return <QuickScreen rid={useRestaurant().id} api="restaurant" />;
}

export function SettingsRoute() {
  return <MenuSettings rid={useRestaurant().id} api="restaurant" />;
}
