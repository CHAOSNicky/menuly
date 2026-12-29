import { lazy, Suspense, useSyncExternalStore } from "react";
import { useT } from "@menuly/i18n";
import type { MenuApiKind } from "@menuly/menu-editor";
import type { MenuPreview as MenuPreviewBody } from "./previewView";

// The menu designs and their fonts load only when one of these pages is opened.
const Branding = lazy(async () => ({
  default: (await import("./BrandingScreen")).BrandingScreen,
}));
const Preview = lazy(async () => ({ default: (await import("./PreviewScreen")).PreviewScreen }));

const Beside = lazy(async () => ({
  default: (await import("./PreviewScreen")).PreviewBeside,
}));

const Shown = lazy(async () => ({ default: (await import("./PreviewScreen")).ShownPreview }));

// A menu the API sent, as its design draws it: the one to be published, or an earlier version.
export function ShownMenu(props: {
  menu: MenuPreviewBody;
  base: string;
  // Called once the menu's design is on the screen.
  onDrawn?: () => void;
}) {
  return (
    <Suspense fallback={<Loading />}>
      <Shown {...props} />
    </Suspense>
  );
}

// Where a phone fits beside a page.
const WIDE = "(min-width: 75rem)";

function useWide(): boolean {
  return useSyncExternalStore(
    (changed) => {
      const query = window.matchMedia?.(WIDE);
      query?.addEventListener("change", changed);
      return () => query?.removeEventListener("change", changed);
    },
    () => window.matchMedia?.(WIDE).matches ?? false,
  );
}

// The preview beside a page on a wide screen; on a narrow one nothing is loaded or read.
export function MenuPreview(props: Props & { round: number }) {
  const wide = useWide();
  return wide ? (
    <Suspense fallback={null}>
      <Beside {...props} />
    </Suspense>
  ) : null;
}

type Props = { rid: string; api: MenuApiKind };

function Loading() {
  const t = useT();
  return <p role="status">{t("common.loading")}</p>;
}

export function BrandingPage(props: Props) {
  return (
    <Suspense fallback={<Loading />}>
      <Branding {...props} />
    </Suspense>
  );
}

export function PreviewPage(props: Props) {
  return (
    <Suspense fallback={<Loading />}>
      <Preview {...props} />
    </Suspense>
  );
}
