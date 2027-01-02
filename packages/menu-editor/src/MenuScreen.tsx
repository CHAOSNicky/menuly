import { useState } from "react";
import type { FormEvent, ReactNode } from "react";
import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, useAuth } from "@menuly/auth-ui";
import { DishCard } from "./DishCard";
import { menuApi } from "./menuApi";
import type { MenuApiKind, MenuCategory, MenuItem } from "./menuApi";
import { useCan } from "./access";
import { useMenu } from "./useMenu";
import { useChangeRequest } from "./useChangeRequest";
import { CONFLICT_MESSAGE } from "./revisionErrors";

type Editing = { kind: "add" } | { kind: "rename"; cid: string; name: string } | null;

// The menu: categories in order, each with its items and prices (FR-4.1 to FR-4.4). The
// structure controls follow the capabilities of the person; the server checks every request.
// `itemPath` gives the route of an item's form ("new" for a new item).
export function MenuScreen({
  rid,
  api,
  itemPath,
  uploadPath,
  aside,
}: {
  rid: string;
  api: MenuApiKind;
  itemPath: (iid: string) => string;
  // The upload of a printed menu, for a person who may (D-202).
  uploadPath?: string;
  // Shown beside the dishes where there is room; `round` changes when the menu is read again.
  aside?: (round: number) => ReactNode;
}) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const { load, reload, retry } = useMenu(api, rid);
  const [editing, setEditing] = useState<Editing>(null);
  const [name, setName] = useState("");
  const [nameError, setNameError] = useState(false);
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  const [shown, setShown] = useState<string | null>(null);
  // A save raises a dish's version; the next change must carry the raised one even before
  // the menu is read again. Versions only grow.
  const [known, setKnown] = useState<Record<string, number>>({});
  const request = useChangeRequest(
    api,
    rid,
    load.status === "ready" ? load.menu.onboarding : undefined,
  );

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("menu.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  }

  const calls = menuApi(client, api, rid, request.requestId);
  const categories = load.menu.categories;
  // A category that is gone filters nothing.
  const chosen = categories.some((c) => c.id === shown) ? shown : null;

  // Runs one change: on success the menu is read again; a refusal is explained and the menu
  // is read again too, so a stale row is replaced by the current one (FR-4.12).
  async function run(
    change: () => Promise<{ ok: boolean; status: number; code: string | undefined }>,
    // A change on a dish leaves a category's name form, and what is typed in it, open.
    keepForm = false,
  ) {
    setBusy(true);
    setProblem(null);
    setNameError(false);
    try {
      const result = await change();
      if (result.ok) {
        if (!keepForm) {
          setEditing(null);
          setName("");
        }
        reload();
      } else if (result.status === 422) {
        setNameError(true);
      } else {
        const refusal = CONFLICT_MESSAGE[result.code ?? ""];
        if (result.code === "category_not_empty") setProblem("menu.error.category_not_empty");
        else if (refusal?.startsWith("change_request.")) setProblem(refusal);
        else if (result.status === 409) setProblem("menu.error.version_conflict");
        else if (result.status === 403) setProblem("menu.error.forbidden");
        else setProblem("auth.error.generic");
        reload();
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  async function submitName(event: FormEvent) {
    event.preventDefault();
    if (editing === null) return;
    const text = name.trim();
    if (text === "" || [...text].length > 80) {
      setNameError(true);
      return;
    }
    await run(() =>
      editing.kind === "add"
        ? calls.createCategory(text)
        : calls.renameCategory(editing.cid, text, categoryVersion(editing.cid)),
    );
  }

  function categoryVersion(cid: string): number {
    return categories.find((c) => c.id === cid)?.version ?? 0;
  }

  async function move(index: number, by: -1 | 1) {
    const ids = categories.map((c) => c.id);
    const [moved] = ids.splice(index, 1);
    ids.splice(index + by, 0, moved as string);
    await run(async () => {
      const result = await calls.reorderCategories(ids);
      return result;
    });
  }

  async function moveDish(category: MenuCategory, index: number, by: -1 | 1) {
    const ids = category.items.map((i) => i.id);
    const [moved] = ids.splice(index, 1);
    ids.splice(index + by, 0, moved as string);
    await run(() => calls.reorderItems(category.id, ids), true);
  }

  const chip = (id: string | null, label: string) => (
    <button
      key={id ?? "all"}
      type="button"
      className="menu-chip"
      aria-pressed={chosen === id}
      onClick={() => setShown(id)}
    >
      {label}
    </button>
  );

  const form = (label: MessageKey) => (
    <form className="menu-name-form" onSubmit={(event) => void submitName(event)} noValidate>
      <Field
        label={t("menu.category.name")}
        value={name}
        onChange={setName}
        autoComplete="off"
        maxLength={160}
        error={nameError ? t("menu.error.name") : null}
      />
      <button type="submit" className="auth-primary" disabled={busy}>
        {t(label)}
      </button>
      <button type="button" className="auth-link-button" onClick={() => setEditing(null)}>
        {t("menu.category.cancel")}
      </button>
    </form>
  );

  return (
    <div className={aside ? "menu-board menu-board-aside" : "menu-board"}>
      <div className="menu-screen">
        <h2>{t("menu.title")}</h2>
        {problem ? (
          <p role="alert" className="auth-error">
            {t(problem)}
          </p>
        ) : null}
        {request.bar}
        {categories.length === 0 ? <p>{t("menu.empty")}</p> : null}
        {uploadPath ? (
          <p>
            <Link to={uploadPath}>{t("menuImport.own.link")}</Link>
          </p>
        ) : null}
        {categories.length > 0 ? (
          <div className="menu-chips" role="group" aria-label={t("menu.categories_label")}>
            {chip(null, t("menu.all"))}
            {categories.map((c) => chip(c.id, c.name))}
          </div>
        ) : null}
        {categories.map((category, index) =>
          chosen !== null && chosen !== category.id ? null : (
            <CategorySection
              key={category.id}
              category={category}
              first={index === 0}
              last={index === categories.length - 1}
              busy={busy}
              locked={request.locked}
              can={can}
              itemPath={itemPath}
              renaming={editing?.kind === "rename" && editing.cid === category.id}
              renameForm={form("menu.category.save")}
              renderDish={(item, i) => (
                <DishCard
                  key={item.id}
                  rid={rid}
                  api={api}
                  item={item}
                  category={category.name}
                  first={i === 0}
                  last={i === category.items.length - 1}
                  busy={busy}
                  locked={request.locked}
                  can={can}
                  itemPath={itemPath}
                  onMove={(by) => void moveDish(category, i, by)}
                  onAvailability={(next) =>
                    void run(async () => {
                      const version = Math.max(known[item.id] ?? 0, item.version);
                      const result = await calls.setAvailability(item.id, next, version);
                      const raised = result.data?.version;
                      if (raised) setKnown((was) => ({ ...was, [item.id]: raised }));
                      return result;
                    }, true)
                  }
                />
              )}
              onRename={() => {
                setNameError(false);
                setName(category.name);
                setEditing({ kind: "rename", cid: category.id, name: category.name });
              }}
              onMove={(by) => void move(index, by)}
              onVisibility={() =>
                void run(async () => {
                  const result = await calls.setCategoryVisibility(
                    category.id,
                    category.visibility === "visible" ? "hidden" : "visible",
                    category.version,
                  );
                  return result;
                })
              }
              onArchive={() =>
                void run(async () => {
                  const result = await calls.archiveCategory(category.id, category.version);
                  return result;
                })
              }
            />
          ),
        )}
        {can("structure") ? (
          editing?.kind === "add" ? (
            form("menu.category.add_submit")
          ) : (
            <button
              type="button"
              className="auth-primary"
              disabled={request.locked}
              onClick={() => {
                setNameError(false);
                setName("");
                setEditing({ kind: "add" });
              }}
            >
              {t("menu.category.add")}
            </button>
          )
        ) : null}
      </div>
      {aside?.(load.generation)}
    </div>
  );
}

function CategorySection({
  category,
  first,
  last,
  busy,
  locked,
  can,
  itemPath,
  renderDish,
  renaming,
  renameForm,
  onRename,
  onMove,
  onVisibility,
  onArchive,
}: {
  category: MenuCategory;
  first: boolean;
  last: boolean;
  busy: boolean;
  locked: boolean;
  can: ReturnType<typeof useCan>;
  itemPath: (iid: string) => string;
  renderDish: (item: MenuItem, index: number) => ReactNode;
  renaming: boolean;
  renameForm: ReactNode;
  onRename: () => void;
  onMove: (by: -1 | 1) => void;
  onVisibility: () => void;
  onArchive: () => void;
}) {
  const t = useT();
  const headingId = `category-${category.id}`;
  const vars = { name: category.name };
  const hidden = category.visibility === "hidden";
  return (
    <section className="menu-category" aria-labelledby={headingId}>
      <div className="menu-category-head">
        <h3 id={headingId}>{category.name}</h3>
        {hidden ? <span className="menu-badge">{t("menu.category.hidden")}</span> : null}
        <div className="menu-actions">
          {can("structure") ? (
            <>
              <button
                type="button"
                className="auth-link-button"
                disabled={busy || locked || first}
                aria-label={t("menu.category.move_up", vars)}
                onClick={() => onMove(-1)}
              >
                {t("menu.short.up")}
              </button>
              <button
                type="button"
                className="auth-link-button"
                disabled={busy || locked || last}
                aria-label={t("menu.category.move_down", vars)}
                onClick={() => onMove(1)}
              >
                {t("menu.short.down")}
              </button>
              <button
                type="button"
                className="auth-link-button"
                disabled={busy || locked}
                aria-label={t("menu.category.rename", vars)}
                onClick={onRename}
              >
                {t("menu.short.rename")}
              </button>
            </>
          ) : null}
          {can("visibility") ? (
            <button
              type="button"
              className="auth-link-button"
              disabled={busy || (locked && hidden)}
              aria-label={t(hidden ? "menu.category.show" : "menu.category.hide", vars)}
              onClick={onVisibility}
            >
              {t(hidden ? "menu.short.show" : "menu.short.hide")}
            </button>
          ) : null}
          {can("structure") ? (
            <button
              type="button"
              className="auth-link-button"
              disabled={busy || locked}
              aria-label={t("menu.category.archive", vars)}
              onClick={onArchive}
            >
              {t("menu.short.archive")}
            </button>
          ) : null}
        </div>
      </div>
      {renaming ? renameForm : null}
      {category.items.length === 0 ? <p className="auth-hint">{t("menu.item.none")}</p> : null}
      <ul className="menu-grid">{category.items.map(renderDish)}</ul>
      {can("create_item") && !locked ? (
        <Link to={`${itemPath("new")}?category=${category.id}`}>{t("menu.item.add")}</Link>
      ) : null}
    </section>
  );
}
