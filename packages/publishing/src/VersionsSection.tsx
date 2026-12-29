import { useCallback, useId, useRef, useState } from "react";
import { formatIst } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { brandingBase, ShownMenu } from "@menuly/branding";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { useChangeRequest } from "@menuly/menu-editor";
import { ConfirmPanel } from "./ConfirmPanel";
import { LoadFailed } from "./LoadFailed";
import { teamApi } from "./publishingApi";
import type { Version } from "./publishingApi";
import { Said } from "./Said";
import { useRead } from "./useRead";

type Open = { no: number; what: "see" | "restore" } | null;

// The versions of a restaurant's live menu for the team, and going back to one of them on
// the restaurant's recorded request (D-197). The routes need `publishing.rollback`.
export function VersionsSection({ rid }: { rid: string }) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(() => teamApi(client, rid).versions(), [client, rid]);
  const first = useRead(read);
  // Older pages, read on demand, and the first page they continue.
  const [older, setOlder] = useState<{
    after: unknown;
    versions: Version[];
    next: number | null;
  } | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState<MessageKey | null>(null);
  const [open, setOpen] = useState<Open>(null);
  // A restore is held here, so that nothing on the list can unmount it or send it again.
  const [restoring, setRestoring] = useState(false);
  // Why a restore was refused while the question stays.
  const [refused, setRefused] = useState<MessageKey | null>(null);

  const page = first.value.status === "ready" ? first.value.data : null;
  const more = older && older.after === page ? older : null;
  const versions = page ? [...page.versions, ...(more?.versions ?? [])] : [];
  const next = more ? more.next : (page?.next_before ?? null);

  async function readOlder(before: number) {
    setBusy(true);
    setProblem(null);
    try {
      const result = await teamApi(client, rid).versions(before);
      if (result.ok && result.data) {
        const data = result.data;
        setOlder({
          after: page,
          versions: [...(more?.versions ?? []), ...data.versions],
          next: data.next_before,
        });
      } else setProblem("publishing.versions.load_failed");
    } catch {
      setProblem("publishing.versions.load_failed");
    } finally {
      setBusy(false);
    }
  }

  function readAgain() {
    setOlder(null);
    first.reload();
  }

  async function restore(no: number, current: number, changeRequest: string) {
    setRestoring(true);
    setRefused(null);
    setProblem(null);
    setDone(null);
    const close = (message: MessageKey) => {
      setOpen(null);
      setProblem(message);
      readAgain();
    };
    try {
      const result = await teamApi(client, rid).restore(no, current, changeRequest);
      const stale = REFUSALS[result.code ?? ""];
      if (result.ok) {
        setOpen(null);
        setDone("publishing.versions.done");
        readAgain();
      } else if (stale) {
        close(stale);
      } else {
        setRefused(
          result.code === "in_open_review"
            ? "publishing.versions.error.in_open_review"
            : result.code === "change_request_required" || result.code === "change_request_invalid"
              ? "change_request.invalid"
              : result.status === 403
                ? "item.error.forbidden"
                : "auth.error.generic",
        );
      }
    } catch {
      // The wait is over or the connection broke; the server may still finish.
      close("publishing.versions.error.no_answer");
    } finally {
      setRestoring(false);
    }
  }

  return (
    <section aria-labelledby="versions-heading">
      <h2 id="versions-heading">{t("publishing.versions.title")}</h2>
      <Said done={done} problem={problem} />
      {problem === "publishing.versions.error.no_answer" ? (
        <button type="button" className="auth-link-button" onClick={readAgain}>
          {t("publishing.versions.reload")}
        </button>
      ) : null}
      {first.failed && page ? (
        <p role="alert" className="auth-error">
          {t("publishing.versions.load_failed")}
        </p>
      ) : null}
      {first.value.status === "loading" ? <p role="status">{t("common.loading")}</p> : null}
      {first.value.status === "error" ? (
        <LoadFailed message="publishing.versions.load_failed" onRetry={first.retry} />
      ) : null}
      {page && page.versions.length === 0 ? <p>{t("publishing.versions.none")}</p> : null}
      <ul className="publishing-versions">
        {versions.map((version) => (
          <Row
            key={version.version_no}
            rid={rid}
            version={version}
            current={page?.current ?? 0}
            open={open?.no === version.version_no ? open.what : null}
            restoring={restoring}
            refused={refused}
            onOpen={(what) => {
              setDone(null);
              setProblem(null);
              setRefused(null);
              setOpen(what ? { no: version.version_no, what } : null);
            }}
            onRestore={(changeRequest) =>
              void restore(version.version_no, page?.current ?? 0, changeRequest)
            }
          />
        ))}
      </ul>
      {next === null ? null : (
        <button
          type="button"
          className="auth-link-button"
          disabled={busy || restoring}
          onClick={() => void readOlder(next)}
        >
          {t("publishing.versions.older")}
        </button>
      )}
    </section>
  );
}

const COUNTS = [
  ["items_added", "publishing.versions.items_added"],
  ["items_changed", "publishing.versions.items_changed"],
  ["items_removed", "publishing.versions.items_removed"],
  ["photos_changed", "publishing.versions.photos"],
  ["categories_added", "publishing.versions.categories_added"],
  ["categories_changed", "publishing.versions.categories_changed"],
  ["categories_removed", "publishing.versions.categories_removed"],
] as const;

function Row({
  rid,
  version,
  current,
  open,
  restoring,
  refused,
  onOpen,
  onRestore,
}: {
  rid: string;
  version: Version;
  current: number;
  open: "see" | "restore" | null;
  restoring: boolean;
  refused: MessageKey | null;
  onOpen: (what: "see" | "restore" | null) => void;
  onRestore: (changeRequest: string) => void;
}) {
  const t = useT();
  const goBack = useRef<HTMLButtonElement>(null);
  const { locale } = useLocale();
  const no = String(version.version_no);
  const when = formatIst(version.published_at, locale, true);
  const changes =
    version.kind === "first"
      ? [t("publishing.versions.first")]
      : [
          ...(version.kind === "restore" && version.restored_from !== null
            ? [t("publishing.versions.restored", { n: String(version.restored_from) })]
            : []),
          ...COUNTS.filter(([field]) => version.changes[field] > 0).map(([field, key]) =>
            t(key, { n: String(version.changes[field]) }),
          ),
          ...(version.changes.branding_changed ? [t("publishing.versions.branding")] : []),
          ...(version.changes.translations_changed ? [t("publishing.versions.translations")] : []),
        ];
  return (
    <li className="publishing-version">
      <h3>
        {t("publishing.versions.number", { n: no })}
        {version.live ? <span className="menu-badge">{t("publishing.versions.live")}</span> : null}
      </h3>
      <p>
        {when}
        {" · "}
        {version.by_team
          ? t("publishing.versions.by_team", { name: version.actor_name })
          : version.actor_name}
        {version.on_request ? ` · ${t("publishing.versions.on_request")}` : null}
      </p>
      <p className="auth-hint">{changes.join(" · ")}</p>
      <div className="publishing-actions">
        <button
          type="button"
          className="auth-link-button"
          aria-expanded={open === "see"}
          aria-label={open === "see" ? undefined : t("publishing.versions.see_version", { n: no })}
          disabled={restoring}
          onClick={() => onOpen(open === "see" ? null : "see")}
        >
          {t(open === "see" ? "publishing.versions.close" : "publishing.versions.see")}
        </button>
        {version.version_no !== current ? (
          <button
            ref={goBack}
            type="button"
            className="auth-link-button"
            aria-expanded={open === "restore"}
            aria-label={t("publishing.versions.go_back_version", { n: no })}
            disabled={restoring}
            onClick={() => onOpen("restore")}
          >
            {t("publishing.versions.go_back")}
          </button>
        ) : null}
      </div>
      {open === "see" ? <VersionPreview rid={rid} no={version.version_no} /> : null}
      {open === "restore" ? (
        <Confirm
          rid={rid}
          when={when}
          busy={restoring}
          problem={refused}
          onCancel={() => {
            onOpen(null);
            goBack.current?.focus();
          }}
          onRestore={onRestore}
        />
      ) : null}
    </li>
  );
}

function VersionPreview({ rid, no }: { rid: string; no: number }) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(() => teamApi(client, rid).version(no), [client, rid, no]);
  const { value, retry } = useRead(read);
  if (value.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (value.status === "error") {
    return <LoadFailed message="publishing.versions.preview_failed" onRetry={retry} />;
  }
  return <ShownMenu menu={value.data.menu} base={brandingBase("admin", rid)} />;
}

const REFUSALS: Record<string, MessageKey> = {
  version_conflict: "publishing.versions.error.version_conflict",
  already_current: "publishing.versions.error.already_current",
};

// Asks once more before going back, with the restaurant's request recorded.
function Confirm({
  rid,
  when,
  busy,
  problem,
  onCancel,
  onRestore,
}: {
  rid: string;
  when: string;
  busy: boolean;
  problem: MessageKey | null;
  onCancel: () => void;
  onRestore: (changeRequest: string) => void;
}) {
  const t = useT();
  const id = useId();
  // A menu with versions is past onboarding, so a change needs the recorded request.
  const request = useChangeRequest("admin", rid, "ended");

  return (
    <ConfirmPanel labelledBy={id}>
      <h4 id={id}>{t("publishing.versions.confirm_title")}</h4>
      <p>{t("publishing.versions.confirm_body", { date: when })}</p>
      {request.bar ? (
        <fieldset className="menu-lock" disabled={busy}>
          {request.bar}
        </fieldset>
      ) : null}
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {busy ? <p role="status">{t("publishing.versions.busy")}</p> : null}
      <div className="publishing-actions">
        <button
          type="button"
          className="auth-primary"
          disabled={busy || request.locked || request.requestId === null}
          onClick={() => {
            if (request.requestId !== null) onRestore(request.requestId);
          }}
        >
          {t("publishing.versions.confirm")}
        </button>
        <button type="button" className="auth-link-button" disabled={busy} onClick={onCancel}>
          {t("actions.cancel")}
        </button>
      </div>
    </ConfirmPanel>
  );
}
