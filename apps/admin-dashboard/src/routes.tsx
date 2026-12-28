import type { ShellRoute } from "@menuly/dashboard-shell";
import { AdminStart } from "./AdminStart";
import { AdminBrandingRoute, AdminPreviewRoute } from "./branding/BrandingRoutes";
import { CheckPage } from "./import/CheckPage";
import { UploadPage } from "./import/UploadPage";
import {
  AdminItemRoute,
  AdminMenuRoute,
  AdminPhotosRoute,
  AdminQuickRoute,
  AdminSettingsRoute,
} from "./menu/MenuRoutes";
import { RestaurantReviewsRoute, ReviewQueueRoute, ReviewRoute } from "./reviews/ReviewRoutes";
import { CreateRestaurant } from "./restaurants/Create";
import { RestaurantDetailPage } from "./restaurants/Detail";
import { RestaurantList } from "./restaurants/List";
import { TeamList } from "./team/TeamList";
import { RestaurantLanguagesRoute, TranslationSheetRoute } from "./translations/TranslationRoutes";
import { Vocabulary } from "./vocabulary/Vocabulary";

// The admin dashboard's route table (T6 design notes). Each route with a capability opens
// only for a session that holds it; the navigation lists the same routes.
export const routes: ShellRoute[] = [
  { path: "/", element: <AdminStart /> },
  {
    path: "/restaurants",
    scope: "internal",
    navKey: "admin.restaurants.title",
    icon: "restaurants",
    capability: "restaurants.access_all",
    element: <RestaurantList />,
  },
  {
    path: "/restaurants/new",
    scope: "internal",
    capability: "restaurants.create",
    element: <CreateRestaurant />,
  },
  {
    path: "/restaurants/:rid",
    scope: "internal",
    capability: "restaurants.access_all",
    element: <RestaurantDetailPage />,
  },
  {
    path: "/restaurants/:rid/quick",
    scope: "internal",
    capability: "restaurants.access_all",
    element: <AdminQuickRoute />,
  },
  {
    path: "/restaurants/:rid/menu",
    scope: "internal",
    capability: "restaurants.draft.edit",
    element: <AdminMenuRoute />,
  },
  {
    path: "/restaurants/:rid/photos",
    scope: "internal",
    capability: "restaurants.photos.upload",
    element: <AdminPhotosRoute />,
  },
  {
    path: "/restaurants/:rid/branding",
    scope: "internal",
    capability: "restaurants.branding.prepare",
    element: <AdminBrandingRoute />,
  },
  {
    path: "/restaurants/:rid/preview",
    scope: "internal",
    capability: "restaurants.access_all",
    element: <AdminPreviewRoute />,
  },
  {
    path: "/restaurants/:rid/menu/items/new",
    scope: "internal",
    capability: "restaurants.draft.edit",
    element: <AdminItemRoute />,
  },
  {
    path: "/restaurants/:rid/menu/items/:iid",
    scope: "internal",
    capability: "restaurants.draft.edit",
    element: <AdminItemRoute />,
  },
  {
    path: "/restaurants/:rid/menu/settings",
    scope: "internal",
    capability: "restaurants.access_all",
    element: <AdminSettingsRoute />,
  },
  {
    path: "/restaurants/:rid/import",
    scope: "internal",
    capability: "restaurants.draft.edit",
    element: <UploadPage />,
  },
  {
    path: "/restaurants/:rid/import/:mid",
    scope: "internal",
    capability: "restaurants.draft.edit",
    element: <CheckPage />,
  },
  {
    path: "/reviews",
    scope: "internal",
    navKey: "reviews.title",
    icon: "reviews",
    capability: "content.review",
    element: <ReviewQueueRoute />,
  },
  {
    path: "/restaurants/:rid/reviews",
    scope: "internal",
    capability: "review.request.send",
    element: <RestaurantReviewsRoute />,
  },
  {
    path: "/restaurants/:rid/reviews/:id",
    scope: "internal",
    capability: "review.request.send",
    element: <ReviewRoute />,
  },
  {
    path: "/restaurants/:rid/languages",
    scope: "internal",
    capability: "restaurants.access_all",
    element: <RestaurantLanguagesRoute />,
  },
  {
    path: "/restaurants/:rid/translations/:locale",
    scope: "internal",
    capability: "translation.review",
    element: <TranslationSheetRoute />,
  },
  {
    path: "/vocabulary",
    scope: "internal",
    navKey: "vocabulary.title",
    icon: "words",
    capability: "platform.settings.manage",
    element: <Vocabulary />,
  },
  {
    path: "/team",
    scope: "internal",
    navKey: "admin.team.title",
    icon: "team",
    capability: "internal.users.manage",
    element: <TeamList />,
  },
];
