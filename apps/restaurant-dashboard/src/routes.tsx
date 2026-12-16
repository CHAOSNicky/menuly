import type { ShellRoute } from "@menuly/dashboard-shell";
import { ContactsRoute } from "./ContactsRoute";
import { MembersRoute } from "./MembersRoute";
import { RestaurantHome } from "./RestaurantHome";
import { RestaurantRoute } from "./RestaurantRoute";
import { Start } from "./Start";

// The restaurant dashboard's route table (T6 design notes). Every screen under /r/:rid
// opens the restaurant first; the navigation lists Members only with `members.manage`.
export const routes: ShellRoute[] = [
  { path: "/", element: <Start /> },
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
