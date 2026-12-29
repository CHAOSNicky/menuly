import { useEffect, useState } from "react";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { dishName } from "./names";
import type { KitchenApi, KitchenLine, KitchenOrder, KitchenState } from "./kitchenApi";
import type { Act } from "./useAct";

type Tools = { api: KitchenApi; busy: boolean; act: Act };

function Dish({ order, line, api, busy, act }: { order: string; line: KitchenLine } & Tools) {
  const t = useT();
  const { locale } = useLocale();
  const name = dishName(line.names, locale);
  // Two parts of one dish, one to pack, must not sound the same.
  const spoken = line.takeaway ? `${name}, ${t("kitchen.pack")}` : name;
  const cancelled = line.state === "cancelled";
  const move = (from: KitchenState, to: KitchenState) =>
    void act(() => api.mark(order, from, to, [line]));
  const button = (text: MessageKey, label: MessageKey, onClick: () => void, main = false) => (
    <button
      type="button"
      className={main ? "kitchen-main" : undefined}
      aria-label={t(label, { dish: spoken })}
      disabled={busy}
      onClick={onClick}
    >
      {t(text)}
    </button>
  );
  return (
    <li className={cancelled ? "kitchen-dish kitchen-cancelled" : "kitchen-dish"}>
      <div className="kitchen-what">
        <span className="kitchen-name">
          {line.quantity} × {name}
        </span>
        {line.takeaway ? <span className="kitchen-pack">{t("kitchen.pack")}</span> : null}
        {line.pack_changed ? <span className="kitchen-tag">{t("kitchen.changed")}</span> : null}
        {line.state === "being_made" ? (
          <span className="kitchen-tag">{t("kitchen.being_made")}</span>
        ) : null}
        {line.state === "ready" ? <span className="kitchen-tag">{t("kitchen.ready")}</span> : null}
        {cancelled ? <strong>{t("kitchen.cancelled")}</strong> : null}
        {line.requests.map((r) => (
          <span key={r.code} className="kitchen-request">
            {r.names[locale] ?? r.names["en"] ?? r.code}
          </span>
        ))}
        {/* As typed, in whatever language: never cut short. */}
        {line.note ? <span className="kitchen-note">{line.note}</span> : null}
      </div>
      <div className="kitchen-buttons">
        {line.state === "in_kitchen"
          ? button(
              "kitchen.start",
              "kitchen.start_of",
              () => move("in_kitchen", "being_made"),
              true,
            )
          : null}
        {line.state === "being_made"
          ? button("kitchen.ready", "kitchen.ready_of", () => move("being_made", "ready"), true)
          : null}
        {line.state === "being_made"
          ? button("kitchen.undo", "kitchen.undo_of", () => move("being_made", "in_kitchen"))
          : null}
        {line.state === "ready"
          ? button("kitchen.undo", "kitchen.undo_of", () => move("ready", "being_made"))
          : null}
        {cancelled
          ? button(
              "kitchen.seen",
              "kitchen.seen_of",
              () => void act(() => api.seen(order, [line.id])),
              true,
            )
          : null}
      </div>
    </li>
  );
}

// False for a moment after the card's dishes change state, so that the second of two quick
// taps does not press the button that took the first one's place.
function useSettled(shown: string) {
  const [settled, setSettled] = useState(shown);
  useEffect(() => {
    if (settled === shown) return;
    const later = setTimeout(() => setSettled(shown), 700);
    return () => clearTimeout(later);
  }, [settled, shown]);
  return settled === shown;
}

// One order on the kitchen screen.
export function KitchenCard({
  order,
  minutes,
  api,
  busy,
  act,
}: { order: KitchenOrder; minutes: string } & Tools) {
  const t = useT();
  const lines = order.lines ?? [];
  const settled = useSettled(lines.map((l) => `${l.id}:${l.state}`).join());
  const held = busy || !settled;
  const title =
    order.table_label ||
    [t(`ordering.source.${order.source}` as MessageKey), order.customer_name]
      .filter(Boolean)
      .join(" · ");
  const fresh = lines.filter((l) => l.state === "in_kitchen");
  const cooking = lines.filter((l) => l.state === "being_made");
  const all = (
    text: MessageKey,
    label: MessageKey,
    from: KitchenState,
    to: KitchenState,
    dishes: KitchenLine[],
  ) => (
    <button
      type="button"
      className="kitchen-main"
      aria-label={t(label, { order: title })}
      disabled={held}
      onClick={() => void act(() => api.mark(order.id, from, to, dishes))}
    >
      {t(text)}
    </button>
  );
  return (
    <li className="kitchen-card">
      <div className="kitchen-head">
        <h2>{title}</h2>
        <span>{minutes}</span>
      </div>
      <ul className="kitchen-dishes">
        {lines.map((line) => (
          <Dish key={line.id} order={order.id} line={line} api={api} busy={held} act={act} />
        ))}
      </ul>
      {fresh.length > 0
        ? all("kitchen.start_all", "kitchen.start_all_of", "in_kitchen", "being_made", fresh)
        : cooking.length > 0
          ? all("kitchen.all_ready", "kitchen.all_ready_of", "being_made", "ready", cooking)
          : null}
    </li>
  );
}
