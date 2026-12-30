import { useCallback, useEffect, useState } from "react";
import { useLocale, useT } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { Menu } from "@menuly/menu-render";
import type { Locale, MenuView } from "@menuly/menu-render";
import type { MenuApiKind } from "@menuly/menu-editor";
import { brandingApi, brandingBase } from "./brandingApi";
import { previewView } from "./previewView";
import type { MenuPreview } from "./previewView";
import { useLoad } from "./useLoad";
import "./branding.css";

// The menu as a diner's phone would draw it, marked as a preview. It opens in the person's
// language where the menu has it.
export function PreviewFrame({ view, onDrawn }: { view: MenuView; onDrawn?: () => void }) {
  const t = useT();
  const { locale: mine } = useLocale();
  const [chosen, setLocale] = useState<Locale | null>(null);
  const [full, setFull] = useState(false);
  const locale = chosen ?? (view.languages.includes(mine) ? mine : "en");
  useEffect(() => {
    if (!full) return;
    const close = (event: KeyboardEvent) => {
      if (event.key === "Escape") setFull(false);
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [full]);
  return (
    <section
      className="branding-preview"
      aria-label={t("branding.preview.title")}
      data-full={full || undefined}
    >
      <div className="branding-preview-bar">
        <p>{t("branding.preview.label")}</p>
        <button type="button" className="auth-link-button" onClick={() => setFull(!full)}>
          {t(full ? "branding.preview.close" : "branding.preview.full")}
        </button>
      </div>
      <div className="branding-phone">
        <Menu
          view={view}
          locale={locale}
          onLocale={setLocale}
          preview
          {...(onDrawn ? { onDrawn } : {})}
          loading={<p className="branding-wait">{t("common.loading")}</p>}
        />
      </div>
    </section>
  );
}

export function ShownPreview({
  menu,
  base,
  onDrawn,
}: {
  menu: MenuPreview;
  base: string;
  onDrawn?: () => void;
}) {
  return <PreviewFrame view={previewView(menu, base)} {...(onDrawn ? { onDrawn } : {})} />;
}

// The saved menu as it is read: waiting, failed with a retry, or drawn.
function SavedMenu({
  read,
  base,
}: {
  read: () => Promise<Parameters<typeof previewView>[0] | null>;
  base: string;
}) {
  const t = useT();
  const { load, reload } = useLoad(read);
  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "ready") return <PreviewFrame view={previewView(load.value, base)} />;
  return (
    <>
      <p role="alert" className="auth-error">
        {t("branding.preview.failed")}
      </p>
      <button type="button" className="auth-link-button" onClick={reload}>
        {t("common.retry")}
      </button>
    </>
  );
}

// The saved menu, for everyone who may open the dashboard.
export function PreviewScreen({ rid, api }: { rid: string; api: MenuApiKind }) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(
    async () => (await brandingApi(client, api, rid).preview()).data ?? null,
    [client, api, rid],
  );
  return (
    <div className="branding-preview-page">
      <h2>{t("branding.preview.title")}</h2>
      <p className="auth-hint">{t("branding.preview.saved_hint")}</p>
      <SavedMenu read={read} base={brandingBase(api, rid)} />
    </div>
  );
}

// The saved menu beside another page. `round` changes when that page's data does, and the
// phone is read again, keeping what it shows until the answer is there.
export function PreviewBeside({
  rid,
  api,
  round,
}: {
  rid: string;
  api: MenuApiKind;
  round: number;
}) {
  const { client } = useAuth();
  const read = useCallback(
    async () => (await brandingApi(client, api, rid).preview()).data ?? null,
    [client, api, rid, round],
  );
  return (
    <div className="branding-beside">
      <SavedMenu read={read} base={brandingBase(api, rid)} />
    </div>
  );
}
