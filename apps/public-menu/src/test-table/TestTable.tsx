import { useCallback, useEffect, useRef, useState } from "react";
import { ask, phoneKey } from "./api";
import type { OrderLine, Phone, Table } from "./api";
import { strings } from "./strings";
import type { Key, Language } from "./strings";

const NAMES: Record<Language, string> = { en: "English", kn: "ಕನ್ನಡ", hi: "हिन्दी", ta: "தமிழ்" };

const REFUSALS: Record<string, Key> = {
  ordering_off: "ordering_off",
  order_waiting: "order_waiting",
  ask_later: "wait",
  throttled: "wait",
  too_many_orders: "wait",
  too_early: "wait",
};

const firstLanguage = (): Language => {
  const wanted = navigator.language.slice(0, 2);
  return wanted in strings ? (wanted as Language) : "en";
};

const inLanguage = <T,>(names: Partial<Record<string, T>>, language: Language) =>
  names[language] ?? names["en"];

interface Chosen extends OrderLine {
  name: string;
}

// The page behind a table's QR code at a test restaurant, to try ordering with real phones.
// Plain on purpose: Ordering on the diner's phone replaces it.
export default function TestTable({ code, pollMs = 3000 }: { code: string; pollMs?: number }) {
  const [language, setLanguage] = useState(firstLanguage);
  const [key] = useState(() => phoneKey(code));
  const [table, setTable] = useState<Table | "unknown" | null>(null);
  const [phone, setPhone] = useState<Phone | null>(null);
  const [chosen, setChosen] = useState<Chosen[]>([]);
  // An order that got no answer is sent again as it was, so nothing is ordered twice.
  const [unanswered, setUnanswered] = useState<object | null>(null);
  const [problem, setProblem] = useState<{ key: Key; values?: Record<string, string> } | null>(
    null,
  );
  // Raised to read the table and its menu again.
  const [reads, setReads] = useState(0);
  const [busy, setBusy] = useState(false);
  const askNow = useRef<() => void>(() => undefined);

  const t = (name: Key, values: Record<string, string> = {}) =>
    strings[language][name].replace(/\{(\w+)\}/g, (all, v: string) => values[v] ?? all);

  useEffect(() => {
    const robots = document.createElement("meta");
    robots.name = "robots";
    robots.content = "noindex";
    document.head.append(robots);
    return () => robots.remove();
  }, []);
  useEffect(() => {
    document.documentElement.lang = language;
  }, [language]);

  useEffect(() => {
    let current = true;
    let timer: number | undefined;
    const read = async () => {
      const answer = await ask(`/tables/${code}`, key);
      if (!current) return;
      if (answer.status === 200) setTable(answer.data as Table);
      else if (answer.status === 404) setTable("unknown");
      else timer = window.setTimeout(() => void read(), pollMs);
    };
    void read();
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [code, key, pollMs, reads]);

  // This phone's state, asked again a little after each answer.
  useEffect(() => {
    let current = true;
    let timer: number | undefined;
    const read = async () => {
      window.clearTimeout(timer);
      const answer = await ask("/table-phones/me", key);
      if (!current) return;
      if (answer.status === 200) setPhone(answer.data as Phone);
      else if (answer.status === 404) setPhone(null);
      timer = window.setTimeout(() => void read(), pollMs);
    };
    askNow.current = () => void read();
    void read();
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [key, pollMs]);

  const run = useCallback(
    async (path: string, body: unknown) => {
      setBusy(true);
      setProblem(null);
      const answer = await ask(path, key, body);
      setBusy(false);
      if (answer.status === 0 || answer.status >= 500) setProblem({ key: "no_answer" });
      else if (answer.status >= 400) {
        setProblem({ key: REFUSALS[answer.code] ?? "not_possible" });
      }
      askNow.current();
      return answer;
    },
    [key],
  );

  const send = async () => {
    const body = unanswered ?? {
      table_code: code,
      client_order_id: crypto.randomUUID(),
      lines: chosen.map((l) => ({
        item_id: l.item_id,
        price_entry_id: l.price_entry_id,
        quantity: l.quantity,
      })),
    };
    const answer = await run("/orders", body);
    // No answer, or "wait": the same order with the same ID is sent next time.
    const again = answer.status === 0 || answer.status === 429 || answer.status >= 500;
    setUnanswered(again ? body : null);
    if (answer.code === "item_unavailable") {
      const gone = Object.keys((answer.data as { errors?: object }).errors ?? {});
      const soldOut = chosen.filter((l) => gone.includes(l.item_id));
      if (soldOut.length > 0) {
        setChosen(chosen.filter((l) => !soldOut.includes(l)));
        setProblem({
          key: "sold_out_removed",
          values: { dishes: soldOut.map((l) => l.name).join(", ") },
        });
      }
      setReads((n) => n + 1);
    }
    if (answer.status === 200) {
      setPhone(answer.data as Phone);
      setChosen([]);
    }
  };

  const add = (line: Chosen) =>
    setChosen((was) => {
      const same = was.find((l) => l.price_entry_id === line.price_entry_id);
      if (!same) return [...was, line];
      return was.map((l) => (l === same ? { ...l, quantity: l.quantity + 1 } : l));
    });

  const state = phone?.state;
  const out =
    state === "refused" || state === "expired" || state === "turned_away" || state === "removed";

  return (
    <main
      style={{
        font: "1rem/1.5 system-ui, sans-serif",
        maxWidth: "30rem",
        margin: "0 auto",
        padding: "0 1rem",
      }}
    >
      <p>
        <strong>{t("test_page")}</strong>
      </p>
      <label>
        {t("language")}{" "}
        <select value={language} onChange={(e) => setLanguage(e.target.value as Language)}>
          {(Object.keys(NAMES) as Language[]).map((l) => (
            <option key={l} value={l}>
              {NAMES[l]}
            </option>
          ))}
        </select>
      </label>
      {table === null ? <p role="status">{t("loading")}</p> : null}
      {table === "unknown" ? <p role="alert">{t("bad_code")}</p> : null}
      {table !== null && table !== "unknown" ? (
        <>
          <h1>{table.restaurant_name}</h1>
          <p>{table.table_label}</p>
          <div aria-live="polite">
            {state === "waiting_for_pin" && phone ? (
              <>
                <p>{t("tell_waiter")}</p>
                <p style={{ fontSize: "3rem", letterSpacing: "0.3em", margin: 0 }}>{phone.pin}</p>
              </>
            ) : null}
            {state === "asking_main_phone" ? <p>{t("asking_main")}</p> : null}
            {state === "connected" ? <p>{t("connected")}</p> : null}
            {out ? <p>{t(state === "turned_away" ? "turned_away" : "ask_staff")}</p> : null}
            {state === "ended" ? <p>{t("disconnected")}</p> : null}
            {phone?.staff_on_the_way || phone?.waiter_call?.on_the_way ? (
              <p>{t("on_the_way")}</p>
            ) : phone?.staff_called ? (
              <p>{t("staff_called")}</p>
            ) : phone?.waiter_call ? (
              <p>{t("waiter_called")}</p>
            ) : null}
          </div>
          {(state === "waiting_for_pin" || state === "asking_main_phone") &&
          !phone?.staff_called &&
          Date.parse(phone?.now ?? "") >= Date.parse(phone?.call_staff_from ?? "") ? (
            <button
              type="button"
              disabled={busy}
              onClick={() => void run("/table-phones/me/call-staff", {})}
            >
              {t("call_staff")}
            </button>
          ) : null}
          {state === "connected" && phone ? (
            <>
              {phone.question ? (
                <p>
                  <strong>{t("question")}</strong>{" "}
                  {[true, false].map((allow) => (
                    <button
                      key={String(allow)}
                      type="button"
                      disabled={busy}
                      onClick={() =>
                        void run(`/table-phones/${phone.question?.phone_id ?? ""}/answer`, {
                          allow,
                        })
                      }
                    >
                      {t(allow ? "yes" : "no")}
                    </button>
                  ))}
                </p>
              ) : null}
              <button type="button" disabled={busy} onClick={() => void run("/waiter-calls", {})}>
                {t("call_waiter")}
              </button>
              {phone.other_phones.map((p, i) => (
                <button
                  key={p.phone_id}
                  type="button"
                  disabled={busy}
                  onClick={() => void run(`/table-phones/${p.phone_id}/make-main`, {})}
                >
                  {t("make_main", { n: String(i + 2) })}
                </button>
              ))}
            </>
          ) : null}
          {problem ? <p role="alert">{t(problem.key, problem.values)}</p> : null}

          {phone && phone.orders.length > 0 ? (
            <section>
              <h2>{t("your_orders")}</h2>
              <ul>
                {phone.orders.flatMap((o) =>
                  o.lines.map((line, i) => (
                    <li key={`${o.id}/${i}`}>
                      <span>
                        {line.quantity} × {inLanguage(line.names, language)?.name}
                      </span>
                      {" — "}
                      <span>₹{(line.unit_paise * line.quantity) / 100}</span>
                      {" — "}
                      <span>{t(`state.${line.state}`)}</span>
                    </li>
                  )),
                )}
              </ul>
            </section>
          ) : null}

          {chosen.length > 0 ? (
            <section>
              <h2>{t("your_choice")}</h2>
              <ul>
                {chosen.map((l) => (
                  <li key={l.price_entry_id}>
                    {l.quantity} × {l.name}
                  </li>
                ))}
              </ul>
              <button type="button" disabled={busy} onClick={() => void send()}>
                {t("send")}
              </button>{" "}
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setChosen([]);
                  setUnanswered(null);
                }}
              >
                {t("empty")}
              </button>
            </section>
          ) : null}

          <h2>{t("menu")}</h2>
          {table.menu.categories.map((c) => (
            <section key={c.id}>
              <h3>{inLanguage(c.names, language)}</h3>
              <ul style={{ padding: 0, listStyle: "none" }}>
                {c.dishes.map((d) => {
                  const dish = inLanguage(d.names, language) ?? "";
                  return (
                    <li key={d.id}>
                      {dish} {!d.is_available ? <em>{t("sold_out")}</em> : null}
                      {d.is_on_request ? <em>{t("ask_price")}</em> : null}
                      {d.is_available
                        ? d.prices.map((p) => {
                            const label = p.label
                              ? `${dish} (${inLanguage(p.label, language) ?? ""})`
                              : dish;
                            return (
                              <span key={p.id}>
                                {" "}
                                ₹{(p.offer_paise ?? p.amount_paise) / 100}{" "}
                                <button
                                  type="button"
                                  aria-label={t("add_dish", { dish: label })}
                                  disabled={busy || unanswered !== null}
                                  onClick={() =>
                                    add({
                                      item_id: d.id,
                                      price_entry_id: p.id,
                                      quantity: 1,
                                      name: label,
                                    })
                                  }
                                >
                                  {t("add")}
                                </button>
                              </span>
                            );
                          })
                        : null}
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
        </>
      ) : null}
    </main>
  );
}
