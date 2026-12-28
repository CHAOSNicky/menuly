import type { ShellRoute } from "@menuly/dashboard-shell";
import { ApprovalRoute } from "./ApprovalRoute";
import { BrandingRoute, PreviewRoute } from "./BrandingRoutes";
import { DietaryRoute } from "./DietaryRoute";
import { NoticesRoute } from "./NoticesRoute";
import { OrdersRoute, TablesRoute, TakeOrderRoute } from "./OrdersRoute";
import { RoleSwitchesRoute } from "./RoleSwitchesRoute";
import { ContactsRoute } from "./ContactsRoute";
import { LanguagesRoute } from "./LanguagesRoute";
import { ItemRoute, MenuRoute, PhotosRoute, QuickRoute, SettingsRoute } from "./MenuRoutes";
import { MembersRoute } from "./MembersRoute";
import { RestaurantHome } from "./RestaurantHome";
import { RestaurantRoute } from "./RestaurantRoute";
import { ReviewRoute, ReviewsRoute } from "./ReviewRoutes";
import { Start } from "./Start";

// The restaurant dashboard's route table (T6 and T7 design notes). Every screen under /r/:rid
// opens the restaurant first; the navigation lists Members only with `members.manage` and the
// menu editor only with `content.draft.edit`. The quick screen is for every role.
export const routes: ShellRoute[] = [
  { path: "/", element: <Start /> },
  {
    path: "/r/:rid/orders",
    navKey: "ordering.title",
    capability: "orders.handle",
    element: (
      <RestaurantRoute>
        <OrdersRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/orders/new",
    capability: "orders.handle",
    element: (
      <RestaurantRoute>
        <TakeOrderRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid",
    navKey: "restaurant.nav.home",
    element: (
      <RestaurantRoute>
        <RestaurantHome />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/quick",
    navKey: "quick.title",
    element: (
      <RestaurantRoute>
        <QuickRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/menu",
    navKey: "menu.title",
    capability: "content.draft.edit",
    element: (
      <RestaurantRoute>
        <MenuRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/photos",
    navKey: "photo.page.title",
    capability: "photos.approve",
    element: (
      <RestaurantRoute>
        <PhotosRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/branding",
    navKey: "branding.title",
    // A restaurant's Save is live at once, so the page needs the approving right (D-116).
    capability: "branding.approve",
    element: (
      <RestaurantRoute>
        <BrandingRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/preview",
    navKey: "branding.nav_preview",
    capability: "dashboard.view",
    element: (
      <RestaurantRoute>
        <PreviewRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/menu/approve",
    capability: "content.approve",
    element: (
      <RestaurantRoute>
        <ApprovalRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/menu/items/new",
    capability: "content.draft.edit",
    element: (
      <RestaurantRoute>
        <ItemRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/menu/items/:iid",
    capability: "content.draft.edit",
    element: (
      <RestaurantRoute>
        <ItemRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/menu/settings",
    // Staff see only availability and price screens (doc 03 §13, D-41).
    capability: "catalog.tax_display.update",
    element: (
      <RestaurantRoute>
        <SettingsRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/reviews",
    navKey: "reviews.title",
    capability: "content.approve",
    element: (
      <RestaurantRoute>
        <ReviewsRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/reviews/:id",
    capability: "content.approve",
    element: (
      <RestaurantRoute>
        <ReviewRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/languages",
    navKey: "languages.title",
    capability: "translation.languages.select",
    element: (
      <RestaurantRoute>
        <LanguagesRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/notices",
    navKey: "notices.title",
    capability: "audit.restaurant.view",
    element: (
      <RestaurantRoute>
        <NoticesRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/dietary",
    capability: "content.dietary_attributes.set",
    element: (
      <RestaurantRoute>
        <DietaryRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/role-switches",
    navKey: "role_switches.link",
    capability: "role_switches.manage",
    element: (
      <RestaurantRoute>
        <RoleSwitchesRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/tables",
    navKey: "tables.title",
    capability: "tables.manage",
    element: (
      <RestaurantRoute>
        <TablesRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/members",
    navKey: "members.title",
    capability: "members.manage",
    element: (
      <RestaurantRoute>
        <MembersRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/contacts",
    navKey: "contacts.title",
    element: (
      <RestaurantRoute>
        <ContactsRoute />
      </RestaurantRoute>
    ),
  },
];
