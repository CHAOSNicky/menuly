import { useCallback, useState } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { brandingBase, ShownMenu } from "@menuly/branding";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { LoadFailed } from "./LoadFailed";
import { MenuState } from "./MenuState";
import type { Timing } from "./MenuState";
import { publishingApi } from "./publishingApi";
import type { Standing } from "./publishingApi";
import { useRead } from "./useRead";

// The first publication: the menu as diners will see it, what is left out, and one button
// (D-42). The route needs `content.approve`.
export function PublishScreen({
  rid,
  publicUrl,
  approvePath,
  ...timing
}: {
  rid: string;
  publicUrl: string;
  approvePath: string;
} & Timing) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(() => publishingApi(client, rid).standing(), [client, rid]);
  const standing = useRead(read);
  const [published, setPublished] = useState(false);
  const { value } = standing;
  const unpublished = value.status === "ready" && value.data.state === "not_published";
  // Publish takes its button away, so the focus goes to where the menu stands.
  const takeFocus = useCallback((element: HTMLDivElement | null) => element?.focus(), []);

  return (
    <>
      <h1>{t("publishing.publish.title")}</h1>
      {value.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {value.status === "error" ? (
        <LoadFailed message="publishing.state.load_failed" onRetry={standing.retry} />
      ) : null}
      {value.status === "ready" && (published || !unpublished) ? (
        <div tabIndex={-1} ref={published ? takeFocus : undefined}>
          <MenuState rid={rid} publicUrl={publicUrl} {...timing} />
        </div>
      ) : null}
      {value.status === "ready" && unpublished && !published ? (
        value.data.approval_waiting ? (
          <>
            <p>{t("publishing.publish.approval_waiting")}</p>
            <p>
              <Link to={approvePath}>{t("menu_approval.title")}</Link>
            </p>
          </>
        ) : (
          <Unpublished
            rid={rid}
            standing={value.data}
            onPublished={() => setPublished(true)}
            onStale={standing.reload}
          />
        )
      ) : null}
    </>
  );
}

function Unpublished({
  rid,
  standing,
  onPublished,
  onStale,
}: {
  rid: string;
  standing: Standing;
  onPublished: () => void;
  onStale: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(() => publishingApi(client, rid).preview(), [client, rid]);
  const preview = useRead(read);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  // The hash of the menu that is on the screen; only that one can be published.
  const [drawn, setDrawn] = useState<string | null>(null);
  const { value } = preview;
  const hash = value.status === "ready" ? value.data.menu_sha256 : null;

  async function publish(hash: string) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await publishingApi(client, rid).publish(hash);
      if (result.ok) {
        onPublished();
        return;
      }
      if (result.code === "content_changed") {
        setProblem("menu_approval.changed");
        // The old menu goes at once; a read that fails leaves none to show.
        setDrawn(null);
        preview.retry();
        onStale();
      } else if (result.code === "menu_empty") setProblem("publishing.publish.empty");
      else if (result.code === "approval_waiting" || result.code === "already_published") onStale();
      else setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {value.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {value.status === "error" ? (
        <LoadFailed message="menu.load_failed" onRetry={preview.retry} />
      ) : null}
      {value.status === "ready" ? (
        <ShownMenu
          key={value.data.menu_sha256}
          menu={value.data.menu}
          base={brandingBase("restaurant", rid)}
          onDrawn={() => setDrawn(value.data.menu_sha256)}
        />
      ) : null}
      {standing.left_out.length > 0 ? (
        <section aria-labelledby="left-out">
          <h2 id="left-out">
            {t("publishing.publish.left_out", { n: String(standing.left_out.length) })}
          </h2>
          <ul className="publishing-left-out">
            {standing.left_out.map((dish) => (
              <li key={dish.item_id}>{dish.name}</li>
            ))}
          </ul>
        </section>
      ) : null}
      {standing.left_out_photos > 0 ? (
        <p>{t("publishing.publish.photos_aside", { n: String(standing.left_out_photos) })}</p>
      ) : null}
      {standing.left_out_branding ? <p>{t("publishing.publish.branding_aside")}</p> : null}
      {problem && !(problem === "menu_approval.changed" && value.status !== "ready") ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      <p>{t("publishing.publish.intro")}</p>
      <button
        type="button"
        className="auth-primary"
        // Only what was shown can be published.
        disabled={busy || hash === null || drawn !== hash}
        onClick={() => {
          if (hash !== null) void publish(hash);
        }}
      >
        {t("publishing.publish.button")}
      </button>
    </>
  );
}
