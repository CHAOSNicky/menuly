import { useCallback, useMemo } from "react";
import type { ReactNode } from "react";
import { useAuth } from "@menuly/auth-ui";
import { LocaleScope, useLocale, useT } from "@menuly/i18n";
import { KitchenCard } from "./KitchenCard";
import { kitchenApi } from "./kitchenApi";
import type { KitchenApi, KitchenOrder, KitchenView } from "./kitchenApi";
import { dashboardBeeper } from "./sounds";
import type { Beeper } from "./sounds";
import { KITCHEN_EXPLAINED, useAct } from "./useAct";
import { mergeById, useFeed } from "./useFeed";
import { useSounds } from "./useSounds";
import type { SoundRules } from "./useSounds";
import "./kitchen.css";

// The answer to "what changed since" put onto what the screen holds, oldest in the kitchen
// first. A card keeps its place however it changes, so nothing moves under a finger.
function merge(last: KitchenView | null, next: KitchenView): KitchenView {
  const held = last && next.change_no >= last.change_no ? last.orders : [];
  return {
    ...next,
    orders: mergeById(
      held,
      next.orders,
      (o) => o.id,
      (o) => o.closed,
    ).sort((a, b) => (a.kitchen_at ?? "").localeCompare(b.kitchen_at ?? "")),
  };
}

const cancelled = (view: KitchenView) =>
  view.orders.flatMap((o) =>
    (o.lines ?? []).filter((l) => l.state === "cancelled").map((l) => l.id),
  );

// One sound for a new order, and one for a cancelled dish, as the cook may be making it. The
// screen's own taps make none.
const rules: SoundRules<KitchenView> = {
  hasNews(before, after) {
    if (!before) return false;
    const orders = new Set(before.orders.map((o) => o.id));
    const dishes = new Set(cancelled(before));
    return (
      after.orders.some((o) => !orders.has(o.id)) || cancelled(after).some((id) => !dishes.has(id))
    );
  },
  needsRepeat: () => false,
};

// Every dish is ready: nothing is left to do until it is served.
const done = (o: KitchenOrder) => (o.lines ?? []).every((l) => l.state === "ready");

type Times = { pollMs?: number; askMs?: number; fullMs?: number };

// The kitchen's screen (D-128, D-196): every order to make, in the kitchen's language. `back`
// leads out, as the page has no navigation of its own.
export function Kitchen({
  rid,
  back,
  pollMs,
  askMs,
  fullMs,
  beeper = dashboardBeeper,
}: Times & { rid: string; back: ReactNode; beeper?: Beeper }) {
  const { client } = useAuth();
  const { locale } = useLocale();
  const api = useMemo(() => kitchenApi(client, rid, askMs), [client, rid, askMs]);
  const ask = useCallback(
    (since: number, signal: AbortSignal) =>
      client.GET("/api/restaurants/{rid}/kitchen/live", {
        params: { path: { rid }, query: { since } },
        signal,
      }),
    [client, rid],
  );
  const feed = useFeed<KitchenView>(ask, merge, {
    ...(pollMs ? { pollMs } : {}),
    ...(askMs ? { askMs } : {}),
    ...(fullMs ? { fullMs } : {}),
  });
  const sound = useSounds(`kitchen:${rid}`, feed.view, beeper, rules);
  const acting = useAct(feed.refresh, KITCHEN_EXPLAINED);
  return (
    <LocaleScope locale={feed.view?.locale ?? locale}>
      <Screen api={api} back={back} feed={feed} sound={sound} acting={acting} />
    </LocaleScope>
  );
}

function Screen({
  api,
  back,
  feed: { view, connection, refresh },
  sound,
  acting: { busy, error, act },
}: {
  api: KitchenApi;
  back: ReactNode;
  feed: ReturnType<typeof useFeed<KitchenView>>;
  sound: ReturnType<typeof useSounds>;
  acting: ReturnType<typeof useAct>;
}) {
  const t = useT();
  const { refresh: readSession } = useAuth();
  // Minutes are counted on the server's clock, so a wrong tablet clock changes nothing.
  const card = (o: KitchenOrder) => {
    const passed = Date.parse(view?.now ?? "") - Date.parse(o.kitchen_at ?? view?.now ?? "");
    return (
      <KitchenCard
        key={o.id}
        order={o}
        minutes={t("ordering.minutes", { n: String(Math.max(0, Math.floor(passed / 60_000))) })}
        api={api}
        busy={busy}
        act={act}
      />
    );
  };
  const orders = view?.orders ?? [];
  const toMake = orders.filter((o) => !done(o));
  const ready = orders.filter(done);

  return (
    <div className="kitchen">
      <div className="kitchen-top">
        {back}
        <h1>{t("kitchen.title")}</h1>
        {sound.on ? null : (
          <button type="button" className="kitchen-main" onClick={sound.switchOn}>
            {t("ordering.sound_on")}
          </button>
        )}
      </div>
      {sound.on ? null : <p>{t("ordering.sound_hint")}</p>}
      {/* Over the page, in sight wherever it is scrolled, and no card moves for it. */}
      <div className="kitchen-messages">
        {connection === "lost" ? (
          <p role="alert" className="kitchen-banner">
            {t("ordering.lost")}
          </p>
        ) : null}
        {connection === "signed_out" ? (
          <div role="alert" className="kitchen-banner">
            <p>{t("ordering.signed_out")}</p>
            <button type="button" onClick={() => void readSession().then(refresh)}>
              {t("ordering.login_again")}
            </button>
          </div>
        ) : null}
        {connection === "no_access" ? (
          <p role="alert" className="kitchen-banner">
            {t("ordering.no_access")}
          </p>
        ) : null}
        {error ? (
          <p role="alert" className="kitchen-banner">
            {t(error)}
          </p>
        ) : null}
      </div>
      {view === null && connection === "ok" ? <p role="status">{t("common.loading")}</p> : null}
      {view && orders.length === 0 ? <p>{t("kitchen.empty")}</p> : null}
      {toMake.length > 0 ? <ul className="kitchen-cards">{toMake.map(card)}</ul> : null}
      {ready.length > 0 ? (
        <details>
          <summary>{t("kitchen.done_title", { n: String(ready.length) })}</summary>
          <ul className="kitchen-cards">{ready.map(card)}</ul>
        </details>
      ) : null}
    </div>
  );
}
