import { useMemo } from "react";
import type { ReactNode } from "react";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import { OrderCard } from "./OrderCard";
import { ordersApi } from "./ordersApi";
import type { LiveOrder } from "./ordersApi";
import { OpenTable } from "./Phones";
import { createBeeper, hasNews, needsRepeat } from "./sounds";
import type { Beeper } from "./sounds";
import { useAct } from "./useAct";
import { useLive } from "./useLive";
import { useSounds } from "./useSounds";
import { WaitingTable } from "./WaitingTable";
import "./ordering.css";

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h2>{title}</h2>
      <ul className="ordering-cards">{children}</ul>
    </section>
  );
}

const live = (o: LiveOrder) => o.lines.some((l) => l.state !== "cancelled");
const waitsForStaff = (o: LiveOrder) => o.lines.some((l) => l.state === "waiting_for_staff");
// Not yet let in: shown with its phone, not as an order for the staff.
const waitsForTable = (o: LiveOrder) =>
  o.lines.every((l) => l.state === "waiting_for_table" || l.state === "cancelled");

const soundRules = { hasNews, needsRepeat };

// One for the whole dashboard, so that the sound stays on across its pages.
const dashboardBeeper = createBeeper();

// The restaurant's orders as they arrive: phones waiting first, then calls, orders waiting
// for staff, orders in work, the served ones folded away, and the open tables.
export function LiveOrders({
  rid,
  pollMs,
  askMs,
  fullMs,
  beeper = dashboardBeeper,
  takeOrder,
}: {
  rid: string;
  pollMs?: number;
  askMs?: number;
  fullMs?: number;
  beeper?: Beeper;
  takeOrder?: ReactNode;
}) {
  const t = useT();
  const { client, refresh: readSession } = useAuth();
  const api = useMemo(() => ordersApi(client, rid), [client, rid]);
  const { view, connection, refresh } = useLive(rid, pollMs, askMs, fullMs);
  const sound = useSounds(rid, view, beeper, soundRules);
  const { busy, error, act } = useAct(refresh);

  // Minutes are counted on the server's clock, so a wrong device clock changes nothing.
  const minutesSince = (since: string) => {
    const passed = Date.parse(view?.now ?? since) - Date.parse(since);
    return String(Math.max(0, Math.floor(passed / 60_000)));
  };
  const minutes = (since: string) => t("ordering.minutes", { n: minutesSince(since) });

  const orders = view?.orders.filter((o) => !o.closed && live(o)) ?? [];
  const waiting = view?.tables.filter((x) => x.phones.some((p) => p.state !== "connected")) ?? [];
  const open = view?.tables.filter((x) => x.visit) ?? [];
  const calls = view?.calls.filter((c) => !c.answered) ?? [];
  const forStaff = orders.filter(waitsForStaff);
  const inWork = orders.filter((o) => !waitsForStaff(o) && !waitsForTable(o) && !o.served_at);
  const served = orders.filter((o) => !waitsForStaff(o) && o.served_at);
  const card = (o: LiveOrder) => (
    <OrderCard
      key={o.id}
      order={o}
      minutes={minutes(o.placed_at)}
      api={api}
      busy={busy}
      act={act}
    />
  );
  const nothing = view && [orders, waiting, open, calls].every((list) => list.length === 0);

  return (
    <>
      <h1>{t("ordering.title")}</h1>
      {takeOrder ? <p>{takeOrder}</p> : null}
      {sound.on ? null : (
        <p className="ordering-sound">
          <button type="button" className="ordering-primary" onClick={sound.switchOn}>
            {t("ordering.sound_on")}
          </button>{" "}
          {t("ordering.sound_hint")}
        </p>
      )}
      {view?.kitchen_silent_since ? (
        <p role="alert" className="ordering-banner">
          {t("ordering.kitchen_silent", { n: minutesSince(view.kitchen_silent_since) })}
        </p>
      ) : null}
      {connection === "lost" ? (
        <p role="alert" className="ordering-banner">
          {t("ordering.lost")}
        </p>
      ) : null}
      {connection === "signed_out" ? (
        <div role="alert" className="ordering-banner">
          <p>{t("ordering.signed_out")}</p>
          <button type="button" onClick={() => void readSession().then(refresh)}>
            {t("ordering.login_again")}
          </button>
        </div>
      ) : null}
      {connection === "no_access" ? (
        <p role="alert" className="ordering-banner">
          {t("ordering.no_access")}
        </p>
      ) : null}
      {error ? (
        <p role="alert" className="auth-error">
          {t(error)}
        </p>
      ) : null}
      {view === null && connection === "ok" ? <p role="status">{t("common.loading")}</p> : null}
      {nothing ? <p>{t("ordering.empty")}</p> : null}

      {waiting.length > 0 ? (
        <Section title={t("ordering.waiting_title")}>
          {waiting.map((x) => (
            <WaitingTable
              key={x.table_id}
              table={x}
              orders={orders}
              minutes={minutes}
              api={api}
              busy={busy}
              act={act}
              refresh={refresh}
            />
          ))}
        </Section>
      ) : null}
      {calls.length > 0 ? (
        <Section title={t("ordering.calls_title")}>
          {calls.map((c) => (
            <li key={c.id} className="ordering-card ordering-actions">
              <strong>{t("ordering.calls_waiter", { table: c.table_label })}</strong>
              <span className="ordering-age">{minutes(c.called_at)}</span>
              <button
                type="button"
                className="ordering-primary"
                disabled={busy}
                onClick={() => void act(() => api.answerCall(c.id))}
              >
                {t("ordering.on_my_way")}
              </button>
            </li>
          ))}
        </Section>
      ) : null}
      {forStaff.length > 0 ? (
        <Section title={t("ordering.to_confirm_title")}>{forStaff.map(card)}</Section>
      ) : null}
      {inWork.length > 0 ? (
        <Section title={t("ordering.in_work_title")}>{inWork.map(card)}</Section>
      ) : null}
      {served.length > 0 ? (
        <details>
          <summary>{t("ordering.served_title", { n: String(served.length) })}</summary>
          <ul className="ordering-cards">{served.map(card)}</ul>
        </details>
      ) : null}
      {open.length > 0 ? (
        <Section title={t("ordering.tables_title")}>
          {open.map((x) => (
            <OpenTable key={x.table_id} table={x} api={api} busy={busy} act={act} />
          ))}
        </Section>
      ) : null}
    </>
  );
}
