import { useMemo, useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { menuApi } from "./menuApi";
import type { MenuApiKind, MenuItem, PriceEntry, UnavailableRule } from "./menuApi";
import { useCan } from "./access";
import { useMenu } from "./useMenu";
import { LoadGate } from "./LoadGate";
import { PriceLine } from "./PriceLine";
import { PriceEditor } from "./PriceEditor";

type Calls = ReturnType<typeof menuApi>;
type Result = { ok: boolean; status: number; data?: { version: number } | undefined };

// The quick screen (FR-4.11): one row per item with the fast-update fields the person may
// change, each saved at once. Staff use it on a phone. The server checks every request.
export function QuickScreen({ rid, api }: { rid: string; api: MenuApiKind }) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const { load, reload, retry } = useMenu(api, rid);
  const [openPrices, setOpenPrices] = useState<string | null>(null);
  const calls = menuApi(client, api, rid);

  return (
    <div className="menu-screen">
      <h2>{t("quick.title")}</h2>
      <LoadGate load={load} retry={retry}>
        {(menu) =>
          menu.categories.every((c) => c.items.length === 0) ? (
            <p>{t("quick.empty")}</p>
          ) : (
            menu.categories
              .filter((c) => c.items.length > 0)
              .map((category) => (
                <section
                  key={category.id}
                  className="menu-category"
                  aria-labelledby={`quick-${category.id}`}
                >
                  <h3 id={`quick-${category.id}`}>{category.name}</h3>
                  <ul className="menu-items">
                    {category.items.map((item) => (
                      <QuickRow
                        key={item.id}
                        item={item}
                        defaultRule={menu.settings.unavailable_default}
                        can={can}
                        calls={calls}
                        reload={reload}
                        pricesOpen={openPrices === item.id}
                        onPrices={() => setOpenPrices(openPrices === item.id ? null : item.id)}
                      />
                    ))}
                  </ul>
                </section>
              ))
          )
        }
      </LoadGate>
    </div>
  );
}

function QuickRow({
  item,
  defaultRule,
  can,
  calls,
  reload,
  pricesOpen,
  onPrices,
}: {
  item: MenuItem;
  defaultRule: UnavailableRule;
  can: ReturnType<typeof useCan>;
  calls: Calls;
  reload: () => void;
  pricesOpen: boolean;
  onPrices: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [saved, setSaved] = useState(false);
  // A save raises the item's version; the next change must carry the raised one even
  // before the menu is read again. Versions only grow.
  const [known, setKnown] = useState(0);
  const version = Math.max(known, item.version);
  const name = item.name || t("menu.item.untitled");
  const vars = { name };
  const unavailable = item.availability === "unavailable";
  const hidden = item.visibility === "hidden";

  // A reload that brings no new prices must not replace what is being typed, so the value
  // is rebuilt only when the content of the prices changes.
  const priceKey = JSON.stringify([item.price_mode, item.prices]);
  const priceValue = useMemo(() => {
    const [priceMode, prices] = JSON.parse(priceKey) as [MenuItem["price_mode"], PriceEntry[]];
    return { priceMode, prices };
  }, [priceKey]);

  // One change at once: it is saved when the control changes. A refusal is explained, and
  // on a stale version (409) the menu is read again so the row shows the other editor's
  // values (FR-4.12).
  async function run(change: () => Promise<Result>) {
    setBusy(true);
    setProblem(null);
    setSaved(false);
    try {
      const result = await change();
      if (result.ok) {
        if (result.data) setKnown(result.data.version);
        setSaved(true);
        reload();
      } else {
        setProblem(
          result.status === 409
            ? "quick.error.version_conflict"
            : result.status === 403
              ? "quick.error.forbidden"
              : "auth.error.generic",
        );
        if (result.status === 409) reload();
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <li className="quick-row">
      <div className="quick-head">
        <span className="quick-name">{name}</span>
        <PriceLine item={item} />
        {hidden ? <span className="menu-badge">{t("menu.item.hidden")}</span> : null}
        {!can("availability") && unavailable ? (
          <span className="menu-badge">{t("menu.item.unavailable")}</span>
        ) : null}
      </div>
      <div className="quick-controls">
        {can("availability") ? (
          <label className="quick-switch">
            <input
              type="checkbox"
              role="switch"
              aria-label={t("quick.available_for", vars)}
              checked={!unavailable}
              disabled={busy}
              onChange={() =>
                void run(() =>
                  calls.setAvailability(
                    item.id,
                    unavailable ? "available" : "unavailable",
                    version,
                  ),
                )
              }
            />
            <span>{t("quick.available")}</span>
          </label>
        ) : null}
        {unavailable && can("rule") ? (
          <label className="quick-rule">
            <span>{t("quick.rule")}</span>
            <select
              aria-label={t("quick.rule_for", vars)}
              value={item.unavailable_display ?? "default"}
              disabled={busy}
              onChange={(event) =>
                void run(() =>
                  calls.setUnavailableDisplay(
                    item.id,
                    event.target.value === "default"
                      ? null
                      : (event.target.value as UnavailableRule),
                    version,
                  ),
                )
              }
            >
              <option value="default">
                {t("quick.rule.default", { value: t(`rule.${defaultRule}` as MessageKey) })}
              </option>
              <option value="hide">{t("rule.hide")}</option>
              <option value="show_as_unavailable">{t("rule.show_as_unavailable")}</option>
            </select>
          </label>
        ) : null}
        {can("price") ? (
          <button
            type="button"
            className="auth-link-button"
            aria-expanded={pricesOpen}
            aria-label={t(pricesOpen ? "quick.close_prices_for" : "quick.edit_prices_for", vars)}
            onClick={onPrices}
          >
            {t(pricesOpen ? "quick.close_prices" : "quick.edit_prices")}
          </button>
        ) : null}
        {can("visibility") ? (
          <button
            type="button"
            className="auth-link-button"
            disabled={busy}
            aria-label={t(hidden ? "menu.category.show" : "menu.category.hide", vars)}
            onClick={() =>
              void run(() =>
                calls.setItemVisibility(item.id, hidden ? "visible" : "hidden", version),
              )
            }
          >
            {t(hidden ? "menu.short.show" : "menu.short.hide")}
          </button>
        ) : null}
      </div>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      {saved ? (
        <p role="status" className="shell-ok">
          {t("quick.saved")}
        </p>
      ) : null}
      {pricesOpen && can("price") ? (
        <PriceEditor
          value={priceValue}
          onSave={async (body) => {
            const result = await calls.putPrices(item.id, { ...body, version });
            if (result.ok) {
              if (result.data) setKnown(result.data.version);
              reload();
            }
            return result;
          }}
          onConflict={reload}
        />
      ) : null}
    </li>
  );
}
