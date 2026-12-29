import type { components } from "@menuly/api-client";
import { fromDocument, Menu } from "@menuly/menu-render";
import { Component, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { NotFoundPage } from "./NotFoundPage";
import { Notice, useTitle } from "./Notice";
import { PausedPage } from "./PausedPage";
import { strings } from "./strings";

type Answer = components["schemas"]["PublicMenu"] | components["schemas"]["PublicMenuPaused"];
type Read = Answer | "loading" | "missing" | "failed";

// The restaurant is that of the host: the first label of {slug}.menuly.co.in.
async function readMenu(): Promise<Read> {
  const slug = window.location.hostname.split(".")[0] ?? "";
  try {
    const response = await fetch(`/api/public/menus/${slug}`, {
      // A request that hangs is given up, so the page offers to try again.
      signal: AbortSignal.timeout(10_000),
    });
    if (response.status === 404) return "missing";
    return response.ok ? ((await response.json()) as Answer) : "failed";
  } catch {
    return "failed";
  }
}

// The menu of the restaurant host, in English until the language picker comes.
export function MenuPage() {
  const [read, setRead] = useState<Read>("loading");
  // Raised to read again.
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let current = true;
    void readMenu().then((answer) => {
      if (current) setRead(answer);
    });
    return () => {
      current = false;
    };
  }, [attempt]);

  if (read === "missing") return <NotFoundPage />;
  if (read === "loading") return <Loading />;
  if (read === "failed") {
    return (
      <Failed
        retry={() => {
          setRead("loading");
          setAttempt((n) => n + 1);
        }}
      />
    );
  }
  if (read.state === "paused") return <PausedPage name={read.name.en} />;
  return <Live menu={read} />;
}

function Loading() {
  return (
    <main className="notice">
      <p role="status">{strings.en.loading}</p>
    </main>
  );
}

function Failed({ retry }: { retry: () => void }) {
  useTitle(strings.en.failed);
  return (
    <Notice title={strings.en.failed}>
      <button type="button" onClick={retry}>
        {strings.en.tryAgain}
      </button>
    </Notice>
  );
}

// The design's code comes after the answer. Where it does not (a weak signal, or
// an old page after a release), the page says so. React.lazy keeps the failed
// import, so trying again loads the whole page.
class DesignBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  override render() {
    if (this.state.failed) return <Failed retry={() => window.location.reload()} />;
    return this.props.children;
  }
}

function Live({ menu }: { menu: components["schemas"]["PublicMenu"] }) {
  useTitle(menu.name.en);
  // One language, so that no picker shows before there is one that reads the others.
  const view = { ...fromDocument(menu), languages: ["en" as const] };
  return (
    <DesignBoundary>
      <main className="menu-page">
        <Menu view={view} locale="en" onLocale={() => {}} loading={<Loading />} />
      </main>
    </DesignBoundary>
  );
}
