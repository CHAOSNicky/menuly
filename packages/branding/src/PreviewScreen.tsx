import { useCallback, useEffect, useState } from "react";
import { useLocale, useT } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { Menu } from "@menuly/menu-render";
import type { Locale, MenuView } from "@menuly/menu-render";
import type { MenuApiKind } from "@menuly/menu-editor";
import { brandingApi, brandingBase } from "./brandingApi";
import { previewView } from "./previewView";
import { useLoad } from "./useLoad";
import "./branding.css";

// The menu as a diner's phone would draw it, marked as a preview. It opens in the person's
// language where the menu has it.
export function PreviewFrame({ view }: { view: MenuView }) {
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
        <Menu view={view} locale={locale} onLocale={setLocale} preview />
      </div>
    </section>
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
  const { load, reload } = useLoad(read);
  return (
    <div className="branding-preview-page">
      <h2>{t("branding.preview.title")}</h2>
      <p className="auth-hint">{t("branding.preview.saved_hint")}</p>
      {load.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {load.status === "error" ? (
        <>
          <p role="alert" className="auth-error">
            {t("branding.preview.failed")}
          </p>
          <button type="button" className="auth-link-button" onClick={reload}>
            {t("common.retry")}
          </button>
        </>
      ) : null}
      {load.status === "ready" ? (
        <PreviewFrame view={previewView(load.value, brandingBase(api, rid))} />
      ) : null}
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
  const { load } = useLoad(read);
  return (
    <div className="branding-beside">
      {load.status === "ready" ? (
        <PreviewFrame view={previewView(load.value, brandingBase(api, rid))} />
      ) : null}
    </div>
  );
}
