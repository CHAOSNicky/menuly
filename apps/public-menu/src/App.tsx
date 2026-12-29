import { lazy, Suspense } from "react";
import { MenuPage } from "./MenuPage";
import { NotFoundPage } from "./NotFoundPage";

// The test page is loaded only where it is asked for, so the menu stays small (QR-4).
const TestTable = lazy(() => import("./test-table/TestTable"));

export function App() {
  const path = window.location.pathname;
  const code = /^\/t\/([a-z0-9]+)$/.exec(path)?.[1];
  if (code) {
    return (
      <Suspense>
        <TestTable code={code} />
      </Suspense>
    );
  }
  return path === "/" ? <MenuPage /> : <NotFoundPage />;
}
