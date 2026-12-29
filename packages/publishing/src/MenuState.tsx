import { useCallback, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useReadOnly } from "@menuly/dashboard-shell";
import { useLocale, useT } from "@menuly/i18n";
import { formatDay } from "./format";
import { LoadFailed } from "./LoadFailed";
import { publishingApi } from "./publishingApi";
import type { Standing, Subscription } from "./publishingApi";
import { useRead } from "./useRead";

export interface Timing {
  // How often a menu that is on its way is read again.
  pollMs?: number;
  // How long it may be on its way before that is said.
  slowMs?: number;
}

// Where the restaurant's menu stands, read again while it is on its way, and, for those who
// may see them, the dates of the trial or subscription.
export function MenuState({
  rid,
  publicUrl,
  publishPath,
  pollMs = 3000,
  slowMs = 120_000,
}: {
  rid: string;
  publicUrl: string;
  // Where Publish is, for someone who may publish and is not there.
  publishPath?: string;
} & Timing) {
  const { client, state: auth } = useAuth();
  const seesBilling =
    auth.status === "signed_in" &&
    (auth.session.memberships
      .find((m) => m.restaurant_id === rid)
      ?.capabilities.includes("billing.status.view") ??
      false);
  const readStanding = useCallback(() => publishingApi(client, rid).standing(), [client, rid]);
  const standing = useRead(readStanding);
  const current = standing.value.status === "ready" ? standing.value.data : null;
  // A render can fail and be tried again; until then the menu is on its way.
  const pending =
    current !== null &&
    (current.state === "going_live" || (current.state === "live" && current.behind));
  const [elapsed, setElapsed] = useState(false);
  useEffect(() => {
    if (!pending) return;
    const id = setTimeout(() => setElapsed(true), slowMs);
    return () => {
      clearTimeout(id);
      setElapsed(false);
    };
  }, [pending, slowMs]);
  const slow = pending && elapsed;
  const { reload, done } = standing;
  useEffect(() => {
    if (!pending) return;
    // Less often once it is known to be slow.
    const id = setTimeout(reload, slow ? pollMs * 5 : pollMs);
    return () => clearTimeout(id);
  }, [pending, slow, done, reload, pollMs]);

  return (
    <>
      {seesBilling ? (
        <WithSubscription rid={rid} state={current?.state}>
          {(subscription) => (
            <>
              <StateLine
                standing={standing}
                slow={slow}
                publicUrl={publicUrl}
                publishPath={publishPath}
                pausedByMenuly={subscription?.paused_by_menuly ?? false}
              />
              {subscription ? <Dates subscription={subscription} /> : null}
            </>
          )}
        </WithSubscription>
      ) : (
        <StateLine
          standing={standing}
          slow={slow}
          publicUrl={publicUrl}
          publishPath={publishPath}
          pausedByMenuly={false}
        />
      )}
    </>
  );
}

function WithSubscription({
  rid,
  state,
  children,
}: {
  rid: string;
  // Where the menu stands: going live starts the trial, so the dates are read again.
  state: Standing["state"] | undefined;
  children: (subscription: Subscription | null) => ReactNode;
}) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(() => publishingApi(client, rid).subscription(), [client, rid]);
  const { value, reload, retry } = useRead(read);
  const before = useRef(state);
  useEffect(() => {
    const was = before.current;
    before.current = state;
    if (was !== undefined && was !== "live" && state === "live") reload();
  }, [state, reload]);
  if (value.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (value.status === "error") {
    return (
      <>
        {children(null)}
        <LoadFailed message="publishing.trial.load_failed" onRetry={retry} />
      </>
    );
  }
  return <>{children(value.data)}</>;
}

function StateLine({
  standing,
  slow,
  publicUrl,
  publishPath,
  pausedByMenuly,
}: {
  standing: ReturnType<typeof useRead<Standing>>;
  slow: boolean;
  publicUrl: string;
  publishPath: string | undefined;
  pausedByMenuly: boolean;
}) {
  const t = useT();
  const readOnly = useReadOnly();
  const { value, retry } = standing;
  if (value.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (value.status === "error") {
    return <LoadFailed message="publishing.state.load_failed" onRetry={retry} />;
  }
  const { state, behind, approval_waiting } = value.data;
  if (state === "not_published") {
    return (
      <>
        <p>{t("publishing.state.not_published")}</p>
        {publishPath && !approval_waiting ? (
          <p>
            <Link to={publishPath}>{t("publishing.publish.title")}</Link>
          </p>
        ) : null}
      </>
    );
  }
  if (state === "going_live") {
    return (
      <p role="status" className="shell-notice">
        {t(slow ? "publishing.state.slow" : "publishing.state.going_live")}
      </p>
    );
  }
  if (state === "paused") {
    // A read-only restaurant is told at the top of the page that nothing can be changed.
    if (readOnly && !pausedByMenuly) return null;
    return (
      <p className="shell-notice">
        {t(
          !pausedByMenuly
            ? "publishing.state.paused"
            : readOnly
              ? "publishing.state.paused_menuly"
              : "publishing.state.paused_menuly_change",
        )}
      </p>
    );
  }
  return (
    <>
      <p role="status" className="shell-ok">
        {t("publishing.state.live")} <a href={publicUrl}>{t("publishing.state.open")}</a>
      </p>
      {behind ? (
        <p role="status">{t(slow ? "publishing.state.slow" : "publishing.state.behind")}</p>
      ) : null}
    </>
  );
}

// The dates of the trial or subscription. `pauses_on` and `access_ends_on` name the day
// something happens, so the words say "on" and "from".
function Dates({ subscription }: { subscription: Subscription }) {
  const t = useT();
  const { locale } = useLocale();
  const { state, trial_ends_on, paid_until, pauses_on, access_ends_on, paused_by_menuly } =
    subscription;
  const day = (value: string) => ({ date: formatDay(value, locale) });
  const lines: string[] = [];
  // Once the restaurant's dashboard has a last day, the pause has happened.
  // While Menuly has paused it, the menu cannot pause again: that day ends the changes.
  const next = access_ends_on
    ? t("publishing.trial.access_ends", day(access_ends_on))
    : pauses_on
      ? t(paused_by_menuly ? "publishing.trial.locks" : "publishing.trial.pauses", day(pauses_on))
      : null;
  if (state === "trialing" && trial_ends_on) {
    lines.push(t("publishing.trial.ends", day(trial_ends_on)));
    // The trial's last day already says when the menu pauses.
    if (next && (paused_by_menuly || pauses_on !== trial_ends_on)) lines.push(next);
  } else if (state === "trial_ended" && trial_ends_on) {
    lines.push(t("publishing.trial.ended", day(trial_ends_on)));
    if (next) lines.push(next);
  } else if (state === "active" && paid_until) {
    lines.push(t("publishing.trial.paid", day(paid_until)));
  } else if (state === "grace" || state === "lapsed") {
    lines.push(t("publishing.trial.ran_out"));
    if (next) lines.push(next);
  }
  return (
    <>
      {lines.map((line) => (
        <p key={line}>{line}</p>
      ))}
    </>
  );
}
