import type { ReactNode } from "react";
import type { MessageKey } from "@menuly/i18n";
import type { IconName } from "./Icon";

// One entry of an app's route table. The navigation lists a route only when it has a
// navKey and the session holds its capability: for a restaurant route (path with :rid)
// the capability of the open restaurant, for an internal one the user's internal
// capabilities. Hiding a link is not a control; the server checks every request.
export interface ShellRoute {
  path: string;
  element: ReactNode;
  navKey?: MessageKey;
  // Where the sidebar lists the entry, "main" unless said; and its picture there.
  navGroup?: "main" | "more";
  icon?: IconName;
  capability?: string;
  scope?: "restaurant" | "internal";
  // A page without the sidebar, so that the whole width is its own.
  bare?: true;
}
