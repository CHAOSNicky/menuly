import { lazy, Suspense } from "react";

// The test page is loaded only where it is asked for, so the menu stays small (QR-4).
const TestTable = lazy(() => import("./test-table/TestTable"));

// T2 skeleton placeholder. Screens arrive with the steps that build them (doc 06).
export function App() {
  const code = /^\/t\/([a-z0-9]+)$/.exec(window.location.pathname)?.[1];
  if (code) {
    return (
      <Suspense>
        <TestTable code={code} />
      </Suspense>
    );
  }
  return (
    <main>
      <h1>Public menu</h1>
    </main>
  );
}
