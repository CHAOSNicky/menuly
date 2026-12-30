import { useReadOnly } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import type { LiveTable, OrdersApi } from "./ordersApi";
import { TwoTaps } from "./TwoTaps";
import type { Act } from "./useAct";

// An open table and the phones that may order and pay there.
export function OpenTable({
  table,
  api,
  busy,
  act,
}: {
  table: LiveTable;
  api: OrdersApi;
  busy: boolean;
  act: Act;
}) {
  const t = useT();
  // Only closing the table is left to a read-only restaurant (D-31).
  const readOnly = useReadOnly();
  const phones = table.phones.filter((p) => p.state === "connected");
  return (
    <li className="ordering-card">
      <h3>{table.label}</h3>
      {phones.length === 0 ? <p className="auth-hint">{t("ordering.no_phone")}</p> : null}
      <ul className="ordering-phones">
        {phones.map((p, i) => {
          const name = t("ordering.phone", { n: String(i + 1) });
          return (
            <li key={p.id} className="ordering-actions">
              <span>{name}</span>
              {p.is_main ? <span className="menu-badge">{t("ordering.main")}</span> : null}
              {readOnly ? null : (
                <>
                  {p.is_main ? null : (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void act(() => api.makeMain(p.id))}
                    >
                      {t("ordering.make_main")}
                    </button>
                  )}
                  <TwoTaps
                    label={t("ordering.remove_phone")}
                    confirm={t("ordering.remove_phone_of", { phone: name })}
                    busy={busy}
                    onConfirm={() => void act(() => api.removePhone(p.id))}
                  />
                </>
              )}
            </li>
          );
        })}
      </ul>
      <div className="ordering-actions">
        {phones.length > 1 && !readOnly ? (
          <TwoTaps
            label={t("ordering.remove_all")}
            confirm={t("ordering.remove_all_of", { table: table.label })}
            busy={busy}
            onConfirm={() => void act(() => api.removeAllPhones(table.table_id))}
          />
        ) : null}
        <TwoTaps
          label={t("ordering.close_table")}
          confirm={t("ordering.close_of", { table: table.label })}
          busy={busy}
          onConfirm={() => void act(() => api.closeTable(table.table_id))}
        />
      </div>
    </li>
  );
}
