import { Home } from "@menuly/dashboard-shell";
import type { ShellRoute } from "@menuly/dashboard-shell";

// The screens of this app arrive in T6 Tasks 9 and 10; until then the shared Home is the start page.
export const routes: ShellRoute[] = [{ path: "/", element: <Home /> }];
