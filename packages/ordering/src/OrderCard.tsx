import { formatRupees } from "@menuly/approvals";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { CancelDish } from "./CancelDish";
import type { LiveLine, LiveOrder, OrdersApi } from "./ordersApi";
import { fullyReady } from "./sounds";
import type { Act } from "./useAct";

const COOKING = new Set(["being_made", "ready", "cancelled"]);

// The dish's name in the screen's language, else in English, with its price's label.
function useDishName() {
  const { locale } = useLocale();
  return (line: LiveLine) => {
    const names = line.names[locale] ?? line.names["en"];
    return names?.label ? `${names.name} (${names.label})` : (names?.name ?? "");
  };
}

// One dish of an order. Without `api` it is only shown.
function Dish({
  order,
  line,
  api,
  busy,
  act,
}: {
  order: LiveOrder;
  line: LiveLine;
  api?: OrdersApi;
  busy: boolean;
  act: Act;
}) {
  const t = useT();
  const { locale } = useLocale();
  const name = useDishName()(line);
  const cancelled = line.state === "cancelled";
  return (
    <li className={cancelled ? "ordering-dish ordering-cancelled" : "ordering-dish"}>
      <span className="ordering-dish-name">
        {line.quantity} × {name}
      </span>
      <span>{formatRupees(line.unit_paise * line.quantity)}</span>
      {line.takeaway ? <span className="menu-badge">{t("ordering.to_pack")}</span> : null}
      {line.requests.map((r) => (
        <span key={r.code} className="menu-badge">
          {r.names[locale] ?? r.names["en"] ?? r.code}
        </span>
      ))}
      {line.note ? <span>{t("ordering.note", { text: line.note })}</span> : null}
      <span className="auth-hint">
        {cancelled
          ? t("ordering.cancelled", {
              reason: t(`ordering.reason.${line.cancel_reason}` as MessageKey),
            })
          : t(`ordering.state.${line.state}`)}
      </span>
      {api && !COOKING.has(line.state) ? (
        <label className="ordering-pack">
          {t("ordering.to_pack")}
          <select
            aria-label={t("ordering.to_pack_of", { dish: name })}
            value={line.takeaway ? line.quantity : 0}
            disabled={busy}
            onChange={(e) =>
              void act(() =>
                api.setTakeaway(order.id, line.id, line.quantity, Number(e.target.value)),
              )
            }
          >
            {Array.from({ length: line.quantity + 1 }, (_, n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
      ) : null}
      {api && line.can_cancel && !cancelled ? (
        <CancelDish
          dish={name}
          busy={busy}
          onCancel={(code, reason) =>
            void act(() => api.cancelDish(order.id, line.id, code, reason))
          }
        />
      ) : null}
    </li>
  );
}

export function Dishes({
  order,
  api,
  busy,
  act,
}: {
  order: LiveOrder;
  api?: OrdersApi;
  busy: boolean;
  act: Act;
}) {
  return (
    <ul className="ordering-dishes">
      {order.lines.map((line) => (
        <Dish
          key={line.id}
          order={order}
          line={line}
          busy={busy}
          act={act}
          {...(api ? { api } : {})}
        />
      ))}
    </ul>
  );
}

// An order that is with the staff or the kitchen, with what can be done with it.
export function OrderCard({
  order,
  minutes,
  api,
  busy,
  act,
}: {
  order: LiveOrder;
  minutes: string;
  api: OrdersApi;
  busy: boolean;
  act: Act;
}) {
  const t = useT();
  const has = (...states: string[]) => order.lines.some((l) => states.includes(l.state));
  const title =
    order.table_label ??
    [t(`ordering.source.${order.source}` as MessageKey), order.customer_name]
      .filter(Boolean)
      .join(" · ");
  return (
    <li className="ordering-card">
      <div className="ordering-card-head">
        <h3>{title}</h3>
        <span className="ordering-age">{minutes}</span>
        <span className="menu-badge">{t("ordering.not_paid")}</span>
        {fullyReady(order) && !order.served_at ? (
          <span className="menu-badge ordering-ready">{t("ordering.order_ready")}</span>
        ) : null}
      </div>
      <Dishes order={order} api={api} busy={busy} act={act} />
      <div className="ordering-actions">
        {has("waiting_for_staff") ? (
          <button
            type="button"
            className="ordering-primary"
            disabled={busy}
            onClick={() => void act(() => api.confirm(order.id))}
          >
            {t("ordering.confirm")}
          </button>
        ) : null}
        {order.served_at ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => void act(() => api.setServed(order.id, false))}
          >
            {t("ordering.unserve")}
          </button>
        ) : has("in_kitchen", "being_made", "ready") ? (
          <button
            type="button"
            className="ordering-serve"
            disabled={busy}
            onClick={() => void act(() => api.setServed(order.id, true))}
          >
            {t("ordering.serve")}
          </button>
        ) : null}
      </div>
    </li>
  );
}
