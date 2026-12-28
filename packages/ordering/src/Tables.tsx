import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import type { ApiClient } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import type { Outcome } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { tablesApi } from "./tablesApi";
import type { Table, TablesApiKind } from "./tablesApi";
import { TwoTaps } from "./TwoTaps";
import "./ordering.css";

const REFUSALS: Record<string, MessageKey> = {
  label_taken: "tables.error.label_taken",
  too_many_tables: "tables.error.too_many",
  table_in_use: "tables.error.in_use",
  validation: "tables.error.name",
};

// Table 2 comes before Table 10.
const byLabel = (tables: Table[]) =>
  [...tables].sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }));

type Act = (run: () => Promise<Outcome<unknown>>) => Promise<boolean>;

// The restaurant's tables, each with its QR code to download. `client` and `locked` are for
// the Menuly team, whose changes after onboarding name the restaurant's request (D-144).
export function Tables({
  rid,
  api,
  client,
  locked = false,
}: {
  rid: string;
  api: TablesApiKind;
  client?: ApiClient;
  locked?: boolean;
}) {
  const t = useT();
  const auth = useAuth();
  const [tables, setTables] = useState<Table[] | "failed" | null>(null);
  const [error, setError] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const [picked, setPicked] = useState<string | null>(null);
  const calls = tablesApi(client ?? auth.client, api, rid);

  const load = useCallback(
    () =>
      tablesApi(auth.client, api, rid)
        .list()
        .then(
          (result) => setTables(result.data?.tables ?? "failed"),
          () => setTables("failed"),
        ),
    [auth.client, api, rid],
  );
  useEffect(() => void load(), [load]);

  const act: Act = async (run) => {
    setBusy(true);
    setError(null);
    let ok = false;
    try {
      const result = await run();
      ok = result.ok;
      if (!ok) setError(REFUSALS[result.code ?? ""] ?? "auth.error.generic");
    } catch {
      setError("auth.error.generic");
    }
    await load();
    setBusy(false);
    return ok;
  };

  const sorted = Array.isArray(tables) ? byLabel(tables) : [];
  // The first table until one is chosen, and again when the chosen one is gone.
  const chosen = sorted.find((x) => x.id === picked) ?? sorted[0];

  return (
    <section>
      <h2>{t("tables.title")}</h2>
      {tables === null ? <p role="status">{t("common.loading")}</p> : null}
      {tables === "failed" ? (
        <>
          <p role="alert" className="auth-error">
            {t("tables.load_failed")}
          </p>
          <button type="button" onClick={() => void load()}>
            {t("common.retry")}
          </button>
        </>
      ) : null}
      {error ? (
        <p role="alert" className="auth-error">
          {t(error)}
        </p>
      ) : null}
      {Array.isArray(tables) ? (
        <>
          {tables.length === 0 ? <p>{t("tables.empty")}</p> : null}
          {chosen ? (
            <>
              <div className="ordering-floor" role="group" aria-label={t("tables.title")}>
                {sorted.map((x) => (
                  <button
                    key={x.id}
                    type="button"
                    className="ordering-tile"
                    aria-pressed={x.id === chosen.id}
                    onClick={() => setPicked(x.id)}
                  >
                    {x.label}
                  </button>
                ))}
              </div>
              <TableCard
                key={chosen.id}
                table={chosen}
                png={calls.qrUrl(chosen.id, "png")}
                svg={calls.qrUrl(chosen.id, "svg")}
                busy={busy}
                locked={locked}
                onRename={(label) => act(() => calls.rename(chosen.id, label))}
                onRemove={() => void act(() => calls.remove(chosen.id))}
              />
            </>
          ) : null}
          <AddTables busy={busy || locked} onAdd={(labels) => act(() => calls.add(labels))} />
        </>
      ) : null}
    </section>
  );
}

function TableCard({
  table,
  png,
  svg,
  busy,
  locked,
  onRename,
  onRemove,
}: {
  table: Table;
  png: string;
  svg: string;
  busy: boolean;
  locked: boolean;
  onRename: (label: string) => Promise<boolean>;
  onRemove: () => void;
}) {
  const t = useT();
  const [renaming, setRenaming] = useState(false);
  const [label, setLabel] = useState(table.label);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (await onRename(label.trim())) setRenaming(false);
  };
  const named = { table: table.label };
  return (
    <div className="ordering-card ordering-tent">
      <img className="ordering-qr" src={svg} alt={t("tables.qr_alt", named)} />
      <div>
        <h3>{table.label}</h3>
        <p className="auth-hint">{table.url}</p>
      </div>
      <div className="ordering-actions">
        <a href={png} download aria-label={t("tables.download_png", named)}>
          PNG
        </a>
        <a href={svg} download aria-label={t("tables.download_svg", named)}>
          SVG
        </a>
        {locked ? null : (
          <>
            <button type="button" onClick={() => setRenaming(!renaming)}>
              {t("tables.rename", named)}
            </button>
            <TwoTaps
              label={t("tables.remove", named)}
              confirm={t("tables.remove_yes", named)}
              busy={busy}
              onConfirm={onRemove}
            />
          </>
        )}
      </div>
      {renaming ? (
        <form className="ordering-actions" onSubmit={(e) => void submit(e)}>
          <label className="ordering-field">
            {t("tables.new_name", named)}
            <input
              value={label}
              maxLength={20}
              required
              onChange={(e) => setLabel(e.target.value)}
            />
          </label>
          <button type="submit" className="ordering-primary" disabled={busy}>
            {t("tables.save_name")}
          </button>
        </form>
      ) : null}
    </div>
  );
}

// Adds a row of numbered tables in one step.
function AddTables({
  busy,
  onAdd,
}: {
  busy: boolean;
  onAdd: (labels: string[]) => Promise<boolean>;
}) {
  const t = useT();
  const [word, setWord] = useState<string | null>(null);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [wrong, setWrong] = useState(false);
  const name = word ?? t("tables.word");

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const first = Number(from);
    const last = Number(to === "" ? from : to);
    const count = last - first + 1;
    if (
      !Number.isInteger(first) ||
      !Number.isInteger(last) ||
      first < 1 ||
      count < 1 ||
      count > 100
    ) {
      setWrong(true);
      return;
    }
    setWrong(false);
    const labels = Array.from({ length: count }, (_, i) => `${name.trim()} ${first + i}`.trim());
    if (await onAdd(labels)) {
      setFrom("");
      setTo("");
    }
  };

  return (
    <form className="ordering-actions" onSubmit={(e) => void submit(e)} noValidate>
      <h3 className="ordering-wide">{t("tables.add_title")}</h3>
      <label className="ordering-field">
        {t("tables.name")}
        <input value={name} maxLength={12} onChange={(e) => setWord(e.target.value)} />
      </label>
      <label className="ordering-field">
        {t("tables.from")}
        <input value={from} inputMode="numeric" onChange={(e) => setFrom(e.target.value)} />
      </label>
      <label className="ordering-field">
        {t("tables.to")}
        <input value={to} inputMode="numeric" onChange={(e) => setTo(e.target.value)} />
      </label>
      <button type="submit" className="ordering-primary" disabled={busy}>
        {t("tables.add")}
      </button>
      {wrong ? (
        <p role="alert" className="auth-error ordering-wide">
          {t("tables.error.numbers")}
        </p>
      ) : null}
    </form>
  );
}
