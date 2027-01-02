import type { ShellRoute } from "@menuly/dashboard-shell";
import { ApprovalRoute } from "./ApprovalRoute";
import { BrandingRoute, PreviewRoute } from "./BrandingRoutes";
import { DietaryRoute } from "./DietaryRoute";
import { CheckRoute, PublishUploadRoute, UploadRoute } from "./ImportRoutes";
import { NoticesRoute } from "./NoticesRoute";
import { KitchenRoute, OrdersRoute, TablesRoute, TakeOrderRoute } from "./OrdersRoute";
import { RoleSwitchesRoute } from "./RoleSwitchesRoute";
import { ContactsRoute } from "./ContactsRoute";
import { LanguagesRoute } from "./LanguagesRoute";
import { ItemRoute, MenuRoute, PhotosRoute, QuickRoute, SettingsRoute } from "./MenuRoutes";
import { MembersRoute } from "./MembersRoute";
import { PublishRoute } from "./PublishRoute";
import { QrRoute } from "./QrRoute";
import { RestaurantHome } from "./RestaurantHome";
import { RestaurantRoute } from "./RestaurantRoute";
import { ReviewRoute, ReviewsRoute } from "./ReviewRoutes";
import { Start } from "./Start";
import { TranslationRoute } from "./TranslationRoute";

// The restaurant dashboard's route table (T6 and T7 design notes). Every screen under /r/:rid
// opens the restaurant first; the navigation lists Members only with `members.manage` and the
// menu editor only with `content.draft.edit`. The quick screen is for every role.
export const routes: ShellRoute[] = [
  { path: "/", element: <Start /> },
  {
    path: "/r/:rid",
    navKey: "restaurant.nav.home",
    icon: "home",
    element: (
      <RestaurantRoute>
        <RestaurantHome />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/orders",
    navKey: "ordering.title",
    icon: "orders",
    capability: "orders.handle",
    element: (
      <RestaurantRoute readOnlyLine="finish">
        <OrdersRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/kitchen",
    navKey: "kitchen.title",
    icon: "orders",
    capability: "orders.handle",
    bare: true,
    element: (
      <RestaurantRoute readOnlyLine="none">
        <KitchenRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/orders/new",
    capability: "orders.handle",
    element: (
      <RestaurantRoute readOnlyLine="finish">
        <TakeOrderRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/quick",
    navKey: "quick.title",
    navGroup: "more",
    element: (
      <RestaurantRoute>
        <QuickRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/qr",
    navKey: "qr.title",
    navGroup: "more",
    capability: "qr.download",
    element: (
      <RestaurantRoute>
        <QrRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/menu",
    navKey: "menu.title",
    icon: "menu",
    capability: "content.draft.edit",
    element: (
      <RestaurantRoute>
        <MenuRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/import",
    capability: "menu.import",
    element: (
      <RestaurantRoute>
        <UploadRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/import/:mid",
    capability: "menu.import",
    element: (
      <RestaurantRoute>
        <CheckRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/import/:mid/publish",
    capability: "menu.import",
    element: (
      <RestaurantRoute>
        <PublishUploadRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/photos",
    navKey: "photo.page.title",
    navGroup: "more",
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
    navGroup: "more",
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
    navGroup: "more",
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
    path: "/r/:rid/publish",
    capability: "content.approve",
    element: (
      <RestaurantRoute>
        <PublishRoute />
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
    navGroup: "more",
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
    path: "/r/:rid/translations/:locale",
    capability: "translation.approve",
    element: (
      <RestaurantRoute>
        <TranslationRoute />
      </RestaurantRoute>
    ),
  },
  {
    path: "/r/:rid/languages",
    navKey: "languages.title",
    navGroup: "more",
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
    navGroup: "more",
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
    navGroup: "more",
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
    icon: "tables",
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
    navGroup: "more",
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
    navGroup: "more",
    element: (
      <RestaurantRoute>
        <ContactsRoute />
      </RestaurantRoute>
    ),
  },
];
