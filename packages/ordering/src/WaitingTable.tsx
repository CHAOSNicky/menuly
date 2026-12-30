import { useReadOnly } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { Dishes } from "./OrderCard";
import type { LiveOrder, LiveTable, OrdersApi } from "./ordersApi";
import { PinEntry } from "./PinEntry";
import { TwoTaps } from "./TwoTaps";
import type { Act } from "./useAct";

// A table with phones waiting to be let in, and what each of them ordered.
export function WaitingTable({
  table,
  orders,
  minutes,
  api,
  busy,
  act,
  refresh,
}: {
  table: LiveTable;
  orders: LiveOrder[];
  minutes: (since: string) => string;
  api: OrdersApi;
  busy: boolean;
  act: Act;
  refresh: () => void;
}) {
  const t = useT();
  // Phones are not let in while the restaurant is read-only (D-31).
  const readOnly = useReadOnly();
  const waiting = table.phones.filter((p) => p.state !== "connected");
  return (
    <li className="ordering-card ordering-waiting">
      <h3>{table.label}</h3>
      <ul className="ordering-phones">
        {waiting.map((p) => (
          <li key={p.id}>
            <span>
              {t(
                p.state === "waiting_for_pin" ? "ordering.phone_waiting" : "ordering.phone_asking",
              )}
            </span>{" "}
            <span>{p.waiting_since ? minutes(p.waiting_since) : null}</span>{" "}
            {p.staff_called ? (
              <strong>
                {t(p.staff_on_the_way ? "ordering.on_the_way" : "ordering.calls_staff")}
              </strong>
            ) : null}
            {orders
              .filter((o) => o.phone_id === p.id)
              .map((o) => (
                <Dishes key={o.id} order={o} busy={busy} act={act} />
              ))}
          </li>
        ))}
      </ul>
      {readOnly ? null : (
        <div className="ordering-actions">
          <PinEntry api={api} tableId={table.table_id} label={table.label} onDone={refresh} />
          {waiting.some((p) => p.staff_called && !p.staff_on_the_way) ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => void act(() => api.onMyWayToPhone(table.table_id))}
            >
              {t("ordering.on_my_way")}
            </button>
          ) : null}
          <TwoTaps
            label={t("ordering.clear")}
            confirm={t("ordering.clear_confirm")}
            busy={busy}
            onConfirm={() => void act(() => api.clearWaiting(table.table_id))}
          />
        </div>
      )}
    </li>
  );
}
