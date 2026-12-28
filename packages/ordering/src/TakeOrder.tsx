import { useCallback, useEffect, useId, useState } from "react";
import type { FormEvent, ReactNode } from "react";
import type { components } from "@menuly/api-client";
import { formatRupees } from "@menuly/approvals";
import { useAuth } from "@menuly/auth-ui";
import { useLocale, useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { CartLines, lineBodies } from "./Cart";
import type { CartLine } from "./Cart";
import { DishPicker } from "./DishPicker";
import "./ordering.css";

type OrderEntry = components["schemas"]["StaffOrderMenu"];
type Body = components["schemas"]["StaffOrderRequest"];
type Source = Body["source"];

const SOURCES: Source[] = ["table", "counter", "takeaway"];

// What the screen says for a refused order.
const REFUSALS: Record<string, MessageKey> = {
  item_unavailable: "ordering.take.sold_out",
  ordering_off: "ordering.take.off",
  order_id_used: "ordering.take.used",
};

type Told = { sent: boolean; key: MessageKey; values?: Record<string, string> } | null;

// An order taken by hand: for a table, at the counter or on the phone. It goes to the
// kitchen at once.
export function TakeOrder({ rid, back }: { rid: string; back?: ReactNode }) {
  const t = useT();
  const { locale } = useLocale();
  const { client } = useAuth();
  const [entry, setEntry] = useState<OrderEntry | "failed" | null>(null);
  const [source, setSource] = useState<Source>("table");
  const [tableId, setTableId] = useState("");
  const [name, setName] = useState("");
  const [lines, setLines] = useState<CartLine[]>([]);
  // One ID for one order: a send repeated with it saves nothing twice.
  const [orderId, setOrderId] = useState(() => crypto.randomUUID());
  // The order that was sent and got no answer: it is sent again as it was.
  const [unanswered, setUnanswered] = useState<Body | null>(null);
  const [busy, setBusy] = useState(false);
  const [told, setTold] = useState<Told>(null);
  const tableField = useId();

  const load = useCallback(
    () =>
      client.GET("/api/restaurants/{rid}/orders/menu", { params: { path: { rid } } }).then(
        ({ data }) => setEntry(data ?? "failed"),
        () => setEntry("failed"),
      ),
    [client, rid],
  );
  useEffect(() => void load(), [load]);

  if (entry === null) return <p role="status">{t("common.loading")}</p>;
  if (entry === "failed") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("ordering.take.load_failed")}
        </p>
        <button type="button" onClick={() => void load()}>
          {t("common.retry")}
        </button>
      </>
    );
  }

  const startNew = () => {
    setLines([]);
    setName("");
    setTableId("");
    setUnanswered(null);
    setOrderId(crypto.randomUUID());
  };

  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || lines.length === 0) return;
    const body: Body = unanswered ?? {
      client_order_id: orderId,
      source,
      ...(source === "table" ? { table_id: tableId } : { customer_name: name.trim() }),
      lines: lineBodies(lines),
    };
    setBusy(true);
    setTold(null);
    let status = 0;
    let code = "";
    let charged: number | undefined;
    let gone: string[] = [];
    try {
      const { data, response, error } = await client.POST("/api/restaurants/{rid}/orders", {
        params: { path: { rid } },
        body,
      });
      status = response.status;
      code = error?.code ?? "";
      charged = data?.total_paise;
      gone = Object.keys(error?.errors ?? {});
    } catch {
      // No connection: no answer.
    }
    setBusy(false);
    if (status === 201) {
      startNew();
      // The server prices the order: a price or an offer may have changed since the menu was read.
      setTold(
        charged === undefined || charged === total
          ? { sent: true, key: "ordering.take.sent" }
          : {
              sent: true,
              key: "ordering.take.sent_total",
              values: { total: formatRupees(charged) },
            },
      );
      void load();
    } else if (status >= 400 && status < 500) {
      // Refused, so nothing was saved and the order may be changed.
      setUnanswered(null);
      if (code === "order_id_used") startNew();
      const soldOut =
        code === "item_unavailable" ? lines.filter((l) => gone.includes(l.itemId)) : [];
      if (code === "item_unavailable") void load();
      if (soldOut.length > 0) {
        setLines(lines.filter((l) => !soldOut.includes(l)));
        setTold({
          sent: false,
          key: "ordering.take.sold_out_named",
          values: { dishes: soldOut.map((l) => l.name).join(", ") },
        });
      } else {
        setTold({ sent: false, key: REFUSALS[code] ?? "ordering.take.refused" });
      }
    } else {
      setUnanswered(body);
      setTold({ sent: false, key: "ordering.take.no_answer" });
    }
  };

  const total = lines.reduce((sum, l) => sum + l.unitPaise * l.quantity, 0);

  return (
    <>
      <h1>{t("ordering.take.title")}</h1>
      {back}
      {entry.is_ordering_on ? null : <p className="auth-hint">{t("ordering.take.off")}</p>}
      <form onSubmit={(e) => void send(e)}>
        <fieldset className="ordering-take" disabled={busy || unanswered !== null}>
          <fieldset className="ordering-choices">
            <legend>{t("ordering.take.where")}</legend>
            {SOURCES.map((s) => (
              <label key={s}>
                <input
                  type="radio"
                  name="source"
                  checked={source === s}
                  onChange={() => setSource(s)}
                />
                {t(`ordering.take.source.${s}`)}
              </label>
            ))}
          </fieldset>
          {source === "table" ? (
            <div className="ordering-field">
              <label htmlFor={tableField}>{t("ordering.take.table")}</label>
              <select
                id={tableField}
                value={tableId}
                required
                onChange={(e) => setTableId(e.target.value)}
              >
                <option value="">{t("ordering.take.choose_table")}</option>
                {byLabel(entry.tables).map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.label}
                  </option>
                ))}
              </select>
            </div>
          ) : (
            <label className="ordering-field">
              {t("ordering.take.name")}
              <input
                value={name}
                maxLength={60}
                required
                onChange={(e) => setName(e.target.value)}
              />
            </label>
          )}
          <DishPicker
            menu={entry.menu}
            locale={locale}
            onAdd={(line) => setLines(add(lines, line))}
          />
          <h2>{t("ordering.take.order")}</h2>
          {lines.length === 0 ? <p>{t("ordering.take.no_dishes")}</p> : null}
          <CartLines menu={entry.menu} lines={lines} onChange={setLines} />
        </fieldset>
        {lines.length > 0 ? (
          <p>
            <strong>{t("ordering.take.total", { total: formatRupees(total) })}</strong>
          </p>
        ) : null}
        {told ? (
          <p
            role={told.sent ? "status" : "alert"}
            className={told.sent ? "shell-ok" : "auth-error"}
          >
            {t(told.key, told.values)}
          </p>
        ) : null}
        <div className="ordering-actions">
          <button type="submit" className="ordering-primary" disabled={busy || lines.length === 0}>
            {t("ordering.take.send")}
          </button>
          {unanswered ? (
            <button
              type="button"
              onClick={() => {
                setUnanswered(null);
                setOrderId(crypto.randomUUID());
                setTold({ sent: false, key: "ordering.take.check_first" });
              }}
            >
              {t("ordering.take.change")}
            </button>
          ) : null}
        </div>
      </form>
    </>
  );
}

// Table 2 comes before Table 10.
const byLabel = <T extends { label: string }>(tables: T[]) =>
  [...tables].sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }));

// The same dish at the same price is one line with a higher count.
function add(lines: CartLine[], line: CartLine): CartLine[] {
  const same = lines.find((l) => l.key === line.key);
  if (!same) return [...lines, line];
  return lines.map((l) => (l === same ? { ...l, quantity: Math.min(50, l.quantity + 1) } : l));
}
