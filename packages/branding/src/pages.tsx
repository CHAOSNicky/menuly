import { lazy, Suspense } from "react";
import { useT } from "@menuly/i18n";
import type { MenuApiKind } from "@menuly/menu-editor";

// The menu designs and their fonts load only when one of these pages is opened.
const Branding = lazy(async () => ({
  default: (await import("./BrandingScreen")).BrandingScreen,
}));
const Preview = lazy(async () => ({ default: (await import("./PreviewScreen")).PreviewScreen }));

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
