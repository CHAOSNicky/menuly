import { useCallback, useEffect, useState } from "react";
import type { FormEvent, ReactNode } from "react";
import type { ApiClient } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import type { Outcome } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { KitchenLanguage } from "./KitchenLanguage";
import { tablesApi } from "./tablesApi";
import type { Settings, TablesApiKind } from "./tablesApi";
import "./ordering.css";

const ROUTES: Settings["order_route"][] = ["staff_first", "kitchen"];
const RULES: Settings["cancel_rule"][] = ["staff", "managers", "until_cooking"];

type Told = { saved: boolean; key: MessageKey } | null;

// Whether tables take orders, where the orders go, and who may cancel a dish.
export function OrderingSettings({
  rid,
  api,
  client,
  locked = false,
  canSetCancelRule,
  taxLink,
}: {
  rid: string;
  api: TablesApiKind;
  client?: ApiClient;
  locked?: boolean;
  canSetCancelRule: boolean;
  // Where the tax display is chosen, when ordering cannot be switched on without it.
  taxLink?: ReactNode;
}) {
  const t = useT();
  const auth = useAuth();
  const [settings, setSettings] = useState<Settings | "failed" | null>(null);
  // What the person chose, until it is saved. Each Save button clears only its own choices.
  const [on, setOn] = useState<boolean | null>(null);
  const [route, setRoute] = useState<Settings["order_route"] | null>(null);
  const [rule, setRule] = useState<Settings["cancel_rule"] | null>(null);
  const [language, setLanguage] = useState<Settings["kitchen_locale"] | null>(null);
  const [told, setTold] = useState<Told>(null);
  const [busy, setBusy] = useState(false);
  const calls = tablesApi(client ?? auth.client, api, rid);

  const load = useCallback(
    () =>
      tablesApi(auth.client, api, rid)
        .settings()
        .then(
          (result) => setSettings(result.data ?? "failed"),
          () => setSettings("failed"),
        ),
    [auth.client, api, rid],
  );
  useEffect(() => void load(), [load]);

  if (settings === null) return <p role="status">{t("common.loading")}</p>;
  if (settings === "failed") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("tables.settings_failed")}
        </p>
        <button type="button" onClick={() => void load()}>
          {t("common.retry")}
        </button>
      </>
    );
  }

  const forgetOrdering = () => {
    setOn(null);
    setRoute(null);
  };
  const forgetRule = () => setRule(null);
  const forgetLanguage = () => setLanguage(null);

  const save = async (
    event: FormEvent,
    run: () => Promise<Outcome<Settings>>,
    forget: () => void,
  ) => {
    event.preventDefault();
    setBusy(true);
    setTold(null);
    try {
      const result = await run();
      if (result.ok && result.data) {
        setSettings(result.data);
        setTold({ saved: true, key: "tables.saved" });
      } else {
        await load();
        setTold({
          saved: false,
          key:
            result.code === "version_conflict"
              ? "ordering.error.version_conflict"
              : result.code === "tax_display_missing"
                ? "tables.tax_first"
                : "auth.error.generic",
        });
      }
      forget();
    } catch {
      setTold({ saved: false, key: "auth.error.generic" });
    }
    setBusy(false);
  };

  const isOn = on ?? settings.ordering_on;
  const chosenRoute = route ?? settings.order_route;
  const chosenRule = rule ?? settings.cancel_rule;
  const chosenLanguage = language ?? settings.kitchen_locale;
  const needsTax = !settings.tax_display_set && !settings.ordering_on;
  const unsaved = isOn !== settings.ordering_on || chosenRoute !== settings.order_route;

  return (
    <section>
      <h2>{t("tables.ordering_title")}</h2>
      {told ? (
        <p
          role={told.saved ? "status" : "alert"}
          className={told.saved ? "shell-ok" : "auth-error"}
        >
          {t(told.key)}
        </p>
      ) : null}
      <form
        onSubmit={(e) =>
          void save(
            e,
            () =>
              calls.setOrdering(
                { ordering_on: isOn, order_route: chosenRoute },
                { ordering_on: settings.ordering_on, order_route: settings.order_route },
              ),
            forgetOrdering,
          )
        }
      >
        <fieldset className="ordering-take" disabled={busy || locked}>
          <label className="ordering-check">
            <input
              type="checkbox"
              checked={isOn}
              disabled={needsTax}
              // Put back to what is saved, it is no choice of the person's any more.
              onChange={(e) =>
                setOn(e.target.checked === settings.ordering_on ? null : e.target.checked)
              }
            />
            {t("tables.ordering_on")}
          </label>
          {needsTax ? (
            <p className="auth-hint">
              {t("tables.tax_first")} {taxLink}
            </p>
          ) : null}
          <fieldset className="ordering-choices">
            <legend>{t("tables.route")}</legend>
            {ROUTES.map((r) => (
              <label key={r}>
                <input
                  type="radio"
                  name="route"
                  checked={chosenRoute === r}
                  onChange={() => setRoute(r === settings.order_route ? null : r)}
                />
                {t(`tables.route.${r}`)}
              </label>
            ))}
          </fieldset>
          <div className="ordering-actions">
            <button type="submit" className="ordering-primary">
              {t("tables.save_ordering")}
            </button>
            {/* Always there, so that a screen reader hears it appear. */}
            <span className="auth-hint" aria-live="polite">
              {unsaved ? t("tables.not_saved") : null}
            </span>
          </div>
        </fieldset>
      </form>
      <h3>{t("tables.rule")}</h3>
      {canSetCancelRule ? (
        <form
          onSubmit={(e) =>
            void save(e, () => calls.setCancelRule(chosenRule, settings.cancel_rule), forgetRule)
          }
        >
          <fieldset className="ordering-take" disabled={busy || locked}>
            <fieldset className="ordering-choices">
              <legend>{t("tables.rule_who")}</legend>
              {RULES.map((r) => (
                <label key={r}>
                  <input
                    type="radio"
                    name="rule"
                    checked={chosenRule === r}
                    onChange={() => setRule(r)}
                  />
                  {t(`tables.rule.${r}`)}
                </label>
              ))}
            </fieldset>
            <button type="submit" className="ordering-primary">
              {t("tables.save_rule")}
            </button>
          </fieldset>
        </form>
      ) : (
        <p>{t(`tables.rule.${settings.cancel_rule}`)}</p>
      )}
      <KitchenLanguage
        chosen={chosenLanguage}
        onChoose={setLanguage}
        disabled={busy || locked}
        onSubmit={(e) =>
          void save(
            e,
            () => calls.setKitchenLocale(chosenLanguage, settings.kitchen_locale),
            forgetLanguage,
          )
        }
      />
    </section>
  );
}
