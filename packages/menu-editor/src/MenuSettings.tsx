import { useId, useState } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { menuApi } from "./menuApi";
import type { MenuApiKind, MenuSettingsValue, TaxDisplay, UnavailableRule } from "./menuApi";
import { useCan } from "./access";
import { useMenu } from "./useMenu";
import { useChangeRequest } from "./useChangeRequest";
import type { ChangeRequestState } from "./useChangeRequest";
import { CONFLICT_MESSAGE } from "./revisionErrors";
import { LoadGate } from "./LoadGate";

const TAX: TaxDisplay[] = ["inclusive", "exclusive", "not_specified"];
const RULES: UnavailableRule[] = ["hide", "show_as_unavailable"];

type Notice = { kind: "saved" } | { kind: "error"; key: MessageKey } | null;
type Tell = { tax: Notice; rule: Notice; search: Notice };
const NONE: Tell = { tax: null, rule: null, search: null };

// The restaurant's menu settings (FR-4.5, D-34, D-44): how prices show tax, what an
// unavailable item does unless it has its own rule, and whether search engines may list the
// menu. Each is saved on its own, guarded by the restaurant's version; a control appears only
// for the person who holds its capability.
export function MenuSettings({ rid, api }: { rid: string; api: MenuApiKind }) {
  const t = useT();
  const { load, reload, retry } = useMenu(api, rid);
  const request = useChangeRequest(
    api,
    rid,
    load.status === "ready" ? load.menu.onboarding : undefined,
  );
  return (
    <div className="menu-screen">
      <h2>{t("settings.title")}</h2>
      {request.bar}
      <LoadGate load={load} retry={retry}>
        {(menu) => (
          <SettingsForm
            rid={rid}
            api={api}
            settings={menu.settings}
            reload={reload}
            request={request}
          />
        )}
      </LoadGate>
    </div>
  );
}

function SettingsForm({
  rid,
  api,
  settings,
  reload,
  request,
}: {
  rid: string;
  api: MenuApiKind;
  settings: MenuSettingsValue;
  reload: () => void;
  request: ChangeRequestState;
}) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const calls = menuApi(client, api, rid, request.requestId);
  const group = useId();
  // What the person chose, until it is saved or the server's values come back after a 409.
  const [taxChoice, setTax] = useState<TaxDisplay | null>(null);
  const [ruleChoice, setRule] = useState<UnavailableRule | null>(null);
  const tax = taxChoice ?? settings.tax_display;
  const rule = ruleChoice ?? settings.unavailable_default;
  const [searchChoice, setSearch] = useState<boolean | null>(null);
  const search = searchChoice ?? settings.search_indexable;
  const [tell, setTell] = useState<Tell>(NONE);
  const [busy, setBusy] = useState(false);
  // The restaurant's version guards the settings: a save raises it, and the next save must
  // carry the raised one even before the menu is read again. Versions only grow.
  const [known, setKnown] = useState(0);
  const version = Math.max(known, settings.version);

  async function save(
    which: keyof Tell,
    change: () => Promise<{
      ok: boolean;
      status: number;
      code?: string | undefined;
      data?: { version: number } | undefined;
    }>,
  ) {
    setBusy(true);
    setTell(NONE);
    try {
      const result = await change();
      if (result.ok) {
        if (result.data) setKnown(result.data.version);
        setTell({ ...NONE, [which]: { kind: "saved" } });
        reload();
      } else {
        const refusal = CONFLICT_MESSAGE[result.code ?? ""];
        const key: MessageKey = refusal?.startsWith("change_request.")
          ? refusal
          : result.status === 409
            ? "settings.error.version_conflict"
            : result.status === 403
              ? "quick.error.forbidden"
              : "auth.error.generic";
        setTell({ ...NONE, [which]: { kind: "error", key } });
        if (result.status === 409) {
          // The other editor's values replace what was chosen.
          setTax(null);
          setRule(null);
          setSearch(null);
          reload();
        }
      }
    } catch {
      setTell({ ...NONE, [which]: { kind: "error", key: "auth.error.generic" } });
    } finally {
      setBusy(false);
    }
  }

  const notice = (n: Notice, savedKey: MessageKey) =>
    n === null ? null : n.kind === "saved" ? (
      <p role="status" className="shell-ok">
        {t(savedKey)}
      </p>
    ) : (
      <p role="alert" className="auth-error">
        {t(n.key)}
      </p>
    );

  return (
    <div className="menu-settings">
      {can("tax") ? (
        <fieldset className="menu-prices">
          <legend>{t("settings.tax.legend")}</legend>
          {TAX.map((value) => (
            <label key={value} className="menu-choice">
              <input
                type="radio"
                name={`${group}-tax`}
                checked={tax === value}
                onChange={() => setTax(value)}
              />
              {t(`settings.tax.${value}` as MessageKey)}
            </label>
          ))}
          {notice(tell.tax, "settings.tax.saved")}
          <button
            type="button"
            className="auth-primary"
            disabled={busy || request.locked}
            onClick={() => void save("tax", () => calls.setTaxDisplay(tax, version))}
          >
            {t("settings.tax.save")}
          </button>
        </fieldset>
      ) : (
        <dl className="menu-readonly">
          <dt>{t("settings.tax.legend")}</dt>
          <dd>{t(`settings.tax.${settings.tax_display}` as MessageKey)}</dd>
        </dl>
      )}
      {can("default") ? (
        <fieldset className="menu-prices">
          <legend>{t("settings.default.legend")}</legend>
          {RULES.map((value) => (
            <label key={value} className="menu-choice">
              <input
                type="radio"
                name={`${group}-rule`}
                checked={rule === value}
                onChange={() => setRule(value)}
              />
              {t(`rule.${value}` as MessageKey)}
            </label>
          ))}
          {notice(tell.rule, "settings.default.saved")}
          <button
            type="button"
            className="auth-primary"
            disabled={busy || (request.locked && rule !== "hide")}
            onClick={() => void save("rule", () => calls.setUnavailableDefault(rule, version))}
          >
            {t("settings.default.save")}
          </button>
        </fieldset>
      ) : (
        <dl className="menu-readonly">
          <dt>{t("settings.default.legend")}</dt>
          <dd>{t(`rule.${settings.unavailable_default}` as MessageKey)}</dd>
        </dl>
      )}
      {/* Held like the tax display. */}
      {can("tax") ? (
        <fieldset className="menu-prices">
          <legend>{t("settings.search.legend")}</legend>
          <label className="menu-choice">
            <input type="checkbox" checked={search} onChange={(e) => setSearch(e.target.checked)} />
            {t("settings.search.label")}
          </label>
          {notice(tell.search, "settings.search.saved")}
          <button
            type="button"
            className="auth-primary"
            disabled={busy || request.locked}
            onClick={() => void save("search", () => calls.setSearchIndexing(search, version))}
          >
            {t("settings.search.save")}
          </button>
        </fieldset>
      ) : (
        <dl className="menu-readonly">
          <dt>{t("settings.search.legend")}</dt>
          <dd>{t(settings.search_indexable ? "settings.search.on" : "settings.search.off")}</dd>
        </dl>
      )}
    </div>
  );
}
