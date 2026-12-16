import type { ReactNode } from "react";
import type { MessageKey } from "@menuly/i18n";

// One entry of an app's route table. The navigation lists a route only when it has a
// navKey and the session holds its capability: for a restaurant route (path with :rid)
// the capability of the open restaurant, for an internal one the user's internal
// capabilities. Hiding a link is not a control; the server checks every request.
export interface ShellRoute {
  path: string;
  element: ReactNode;
  navKey?: MessageKey;
  capability?: string;
  scope?: "restaurant" | "internal";
}
