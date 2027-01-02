import { useEffect, useState } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import type { MessageKey, Vars } from "@menuly/i18n";
import { outcome } from "@menuly/dashboard-shell";
import { namingRequest, useChangeRequest } from "@menuly/menu-editor";
import { fieldKey } from "./codes";
import { countRows, nameOf } from "./draft";
import { importApi } from "./importApi";
import type { Applied, ImportRow, MenuImport } from "./importApi";

export type Onboarding = "open" | "waiting" | "ended" | undefined;

// What the server refuses to add with, and the text of each.
const REFUSALS: Record<string, MessageKey> = {
  nothing_to_add: "menuImport.add.nothing",
  import_translating: "menuImport.translating",
  import_closed: "menuImport.closed",
  version_conflict: "menuImport.conflict",
  change_request_required: "change_request.locked",
  change_request_invalid: "change_request.invalid",
  onboarding_approval_open: "change_request.waiting",
};

// The team's adding of the accepted rows to the restaurant's menu. Once onboarding has ended this needs the
// restaurant's recorded request, as every change of the team does (D-144).
export function AddToMenu({
  rid,
  upload,
  unsaved,
  untranslated,
  onAdded,
}: {
  rid: string;
  upload: MenuImport;
  // A row holds typed changes that are not saved.
  unsaved: boolean;
  // Accepted texts still have no draft in a ticked language.
  untranslated: boolean;
  onAdded: (result: Applied, onboarding: Onboarding) => void;
}) {
  const t = useT();
  const { client } = useAuth();
  // null until known. A failed read limits nothing: the server checks the request.
  const [scope, setScope] = useState<{ onboarding: Onboarding } | null>(null);
  const [problem, setProblem] = useState<{ key: MessageKey; vars?: Vars } | null>(null);
  const [busy, setBusy] = useState(false);
  const request = useChangeRequest("admin", rid, scope?.onboarding);

  useEffect(() => {
    let live = true;
    client
      .GET("/api/admin/restaurants/{rid}/menu", { params: { path: { rid } } })
      .then(outcome)
      .then(
        (menu) => {
          if (live) setScope({ onboarding: menu.data?.onboarding });
        },
        () => {
          if (live) setScope({ onboarding: undefined });
        },
      );
    return () => {
      live = false;
    };
  }, [client, rid]);

  const { sections, dishes, left } = countRows(upload.rows);
  const nothing = sections === 0 && dishes === 0;

  // The field errors name the row: "rows.<id>.<field>".
  function refused(errors: Record<string, string>) {
    const [field, code] = Object.entries(errors)[0] ?? ["", ""];
    const row: ImportRow | undefined = upload.rows.find((r) => field.startsWith(`rows.${r.id}.`));
    if (!row) return setProblem({ key: "auth.error.generic" });
    setProblem({
      key: "menuImport.add.refused",
      vars: { name: nameOf(row) || t("menuImport.no_name"), reason: t(fieldKey(code)) },
    });
  }

  async function add() {
    if (!window.confirm(t("menuImport.add.confirm"))) return;
    setProblem(null);
    setBusy(true);
    try {
      const sender = request.requestId === null ? client : namingRequest(client, request.requestId);
      const result = await importApi(sender, "admin", rid).apply(upload.id);
      if (result.ok && result.data) onAdded(result.data, scope?.onboarding);
      else if (result.status === 422) refused(result.errors ?? {});
      else setProblem({ key: REFUSALS[result.code ?? ""] ?? "auth.error.generic" });
    } catch {
      setProblem({ key: "auth.error.generic" });
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="import-add">
      <h2>{t("menuImport.add.title")}</h2>
      {request.bar}
      {nothing ? (
        <p>{t("menuImport.add.nothing")}</p>
      ) : (
        <p>{t("menuImport.add.ready", { dishes: String(dishes) })}</p>
      )}
      {left > 0 && !nothing ? <p>{t("menuImport.add.left", { count: String(left) })}</p> : null}
      {untranslated && !nothing ? <p>{t("menuImport.add.no_translations")}</p> : null}
      {unsaved ? <p>{t("menuImport.add.unsaved")}</p> : null}
      {problem ? (
        <p role="alert" className="auth-error">
          {t(problem.key, problem.vars)}
        </p>
      ) : null}
      <button
        type="button"
        className="auth-primary"
        disabled={busy || nothing || unsaved || scope === null || request.locked}
        onClick={() => void add()}
      >
        {t("menuImport.add.title")}
      </button>
    </section>
  );
}

export function AddResult({
  rid,
  result,
  onboarding,
  rows,
}: {
  rid: string;
  result: Applied;
  onboarding: Onboarding;
  rows: ImportRow[];
}) {
  const t = useT();
  const name = (id: string) => {
    const row = rows.find((r) => r.id === id);
    return (row && nameOf(row)) || t("menuImport.no_name");
  };
  return (
    <section className="import-add">
      <p role="status">
        {t("menuImport.add.done", {
          dishes: String(result.dishes),
          sections: String(result.sections),
          translations: String(result.translations),
        })}
      </p>
      <p>{t(onboarding === "ended" ? "menuImport.add.told_note" : "menuImport.add.draft_note")}</p>
      {result.translations_not_added > 0 ? (
        <p>
          {t("menuImport.add.translations_left", {
            count: String(result.translations_not_added),
          })}
        </p>
      ) : null}
      {result.not_added.length > 0 ? (
        <>
          <p>{t("menuImport.add.not_added")}</p>
          <ul>
            {result.not_added.map((n) => (
              <li key={n.row_id}>
                {`${name(n.row_id)}: ${t(`menuImport.add.reason.${n.reason}`)}`}
              </li>
            ))}
          </ul>
        </>
      ) : null}
      <p>
        <Link to={`/restaurants/${rid}/menu`}>{t("menuImport.add.see_menu")}</Link>
      </p>
    </section>
  );
}
