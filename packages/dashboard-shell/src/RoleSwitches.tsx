import { useCallback, useEffect, useState } from "react";
import type { components } from "@menuly/api-client";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { outcome } from "./membersApi";
import { useReadOnly } from "./readOnly";

type Switch = components["schemas"]["RoleSwitch"];
type Load = { status: "loading" } | { status: "error" } | { status: "ready"; switches: Switch[] };

// The Owner's switches over what Managers and Staff may do (D-115); the Platform Owner sees the
// same ones. Each is changed with one press; a refusal puts it back.
export function RoleSwitches({ api, rid }: { api: "restaurant" | "admin"; rid: string }) {
  const t = useT();
  const { client } = useAuth();
  const readOnly = useReadOnly();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    const params = { params: { path: { rid } } };
    (api === "admin"
      ? client.GET("/api/admin/restaurants/{rid}/role-switches", params)
      : client.GET("/api/restaurants/{rid}/role-switches", params)
    )
      .then(outcome)
      .then(
        (result) => {
          if (!live) return;
          setLoad(
            result.ok && result.data
              ? { status: "ready", switches: result.data.switches }
              : { status: "error" },
          );
        },
        () => {
          if (live) setLoad({ status: "error" });
        },
      );
    return () => {
      live = false;
    };
  }, [client, api, rid, tick]);

  const set = useCallback((key: Switch["key"], isOn: boolean) => {
    setLoad((was) =>
      was.status === "ready"
        ? {
            status: "ready",
            switches: was.switches.map((s) => (s.key === key ? { ...s, is_on: isOn } : s)),
          }
        : was,
    );
  }, []);

  async function change(s: Switch) {
    setBusy(s.key);
    setProblem(null);
    set(s.key, !s.is_on);
    const init = {
      params: { path: { rid, key: s.key } },
      body: { is_on: !s.is_on, from: s.is_on },
    };
    try {
      const result = outcome(
        api === "admin"
          ? await client.PUT("/api/admin/restaurants/{rid}/role-switches/{key}", init)
          : await client.PUT("/api/restaurants/{rid}/role-switches/{key}", init),
      );
      if (result.ok) return;
      set(s.key, s.is_on);
      if (result.status === 409) {
        setProblem("role_switches.conflict");
        setTick((n) => n + 1);
      } else setProblem("role_switches.failed");
    } catch {
      set(s.key, s.is_on);
      setProblem("role_switches.failed");
    } finally {
      setBusy(null);
    }
  }

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("role_switches.load_failed")}
        </p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setLoad({ status: "loading" });
            setTick((n) => n + 1);
          }}
        >
          {t("common.retry")}
        </button>
      </>
    );
  }
  return (
    <>
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem)}
        </p>
      ) : null}
      <ul className="review-list">
        {load.switches.map((s) => (
          <li key={s.key} className="review-list-item">
            <label className="menu-choice">
              <input
                type="checkbox"
                role="switch"
                checked={s.is_on}
                disabled={busy !== null || readOnly}
                onChange={() => void change(s)}
              />
              {t(`role_switches.${s.key}` as MessageKey)}
            </label>
            {s.available ? null : <span className="auth-hint">{t("role_switches.later")}</span>}
          </li>
        ))}
      </ul>
    </>
  );
}
