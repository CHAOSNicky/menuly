import type { ShellRoute } from "@menuly/dashboard-shell";
import { AdminStart } from "./AdminStart";
import { CreateRestaurant } from "./restaurants/Create";
import { RestaurantDetailPage } from "./restaurants/Detail";
import { RestaurantList } from "./restaurants/List";
import { TeamList } from "./team/TeamList";

// The admin dashboard's route table (T6 design notes). Each route with a capability opens
// only for a session that holds it; the navigation lists the same routes.
export const routes: ShellRoute[] = [
  { path: "/", element: <AdminStart /> },
  {
    path: "/restaurants",
    scope: "internal",
    navKey: "admin.restaurants.title",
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
    path: "/team",
    scope: "internal",
    navKey: "admin.team.title",
    capability: "internal.users.manage",
    element: <TeamList />,
  },
];
