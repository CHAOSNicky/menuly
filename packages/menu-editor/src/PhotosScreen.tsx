import { useEffect, useId, useRef, useState } from "react";
import type { ChangeEvent, RefObject } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { useAuth } from "@menuly/auth-ui";
import { useLeaveGuard, useReadOnly } from "@menuly/dashboard-shell";
import { menuApi } from "./menuApi";
import type { Menu, MenuApiKind, MenuItem } from "./menuApi";
import { useCan } from "./access";
import { savedKey } from "./savedKey";
import { useMenu } from "./useMenu";
import { useChangeRequest } from "./useChangeRequest";
import { LoadGate } from "./LoadGate";
import { usePhotoUploads } from "./usePhotoUploads";
import type { NewPhoto } from "./usePhotoUploads";
import { NOT_A_PICTURE } from "./PhotoField";
import { FileThumbnail, PhotoPicture } from "./PhotoPicture";
import { PhotoTerms } from "./PhotoTerms";
import { EMPTY_TERMS, photoTerms } from "./photoTerms";
import type { PhotoTermsErrors, PhotoTermsValue } from "./photoTerms";
import { PICTURE_TYPES, uploadErrorKey } from "./uploads";
import { CONFLICT_MESSAGE } from "./revisionErrors";

// The most photos one Save holds.
const MAX_PHOTOS = 60;

// The photos of many dishes: files are picked at once, each gets its dish, and one Save
// covers them all. Below, every dish with the photo it shows.
export function PhotosScreen({ api, rid }: { api: MenuApiKind; rid: string }) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const readOnly = useReadOnly() && api === "restaurant";
  const { load, reload, retry } = useMenu(api, rid);
  const menu = load.status === "ready" ? load.menu : undefined;
  const request = useChangeRequest(api, rid, menu?.onboarding);
  const uploads = usePhotoUploads(api, rid);
  const { entries } = uploads;
  // What was ticked holds for the files it was ticked for; a new one asks again.
  const [ticked, setTicked] = useState<{ files: File[]; value: PhotoTermsValue } | null>(null);
  const [termsErrors, setTermsErrors] = useState<PhotoTermsErrors>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [notice, setNotice] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  // The menu that a refusal showed to be out of date, until it is read again.
  const [outdated, setOutdated] = useState<Menu | null>(null);
  // The new row of a file picked at a dish, to be brought into sight.
  const [newKey, setNewKey] = useState<number | null>(null);
  // Raised by a refused Save: the focus goes to the first field in question.
  const [toError, setToError] = useState(0);
  // Raised by a Save that went through: the focus goes back to "Add photos", once the
  // button is on again.
  const [saved, setSaved] = useState(0);
  const root = useRef<HTMLDivElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const many = useRef<HTMLInputElement>(null);
  const one = useRef<HTMLInputElement>(null);
  const pickFor = useRef("");
  useEffect(() => {
    if (toError) {
      root.current
        ?.querySelector<HTMLElement>('[aria-invalid="true"], [data-question] select')
        ?.focus();
    }
  }, [toError]);
  useEffect(() => {
    if (saved) addButton.current?.focus();
  }, [saved]);
  useEffect(() => {
    if (newKey === null) return;
    const select = root.current?.querySelector<HTMLSelectElement>(`[data-key="${newKey}"] select`);
    select?.scrollIntoView?.({ block: "center" });
    select?.focus({ preventScroll: true });
  }, [newKey]);
  useLeaveGuard(entries.length > 0, t("photo.page.leave"));

  const categories = menu?.categories.filter((c) => c.items.length > 0) ?? [];
  const dishes = new Map<string, MenuItem>(
    categories.flatMap((c) => c.items).map((i) => [i.id, i]),
  );
  const nameOf = (item: MenuItem | undefined) => item?.name || t("menu.item.untitled");
  // A dish that left the menu is no choice any more.
  const dishOf = (e: NewPhoto) => (dishes.has(e.item) ? e.item : "");
  const twice = new Set(
    entries
      .filter((e, i) => dishOf(e) && entries.findIndex((o) => dishOf(o) === dishOf(e)) < i)
      .map((e) => e.key),
  );
  const fresh = menu !== outdated;
  const conflicts = fresh ? entries.filter((e) => e.conflict && dishOf(e)) : [];
  // What a Save will replace is noted when a dish is chosen, and again only when a
  // conflict shows the person the photo that is there now.
  if (menu && fresh) {
    for (const e of entries) {
      if (e.replaces === undefined && dishOf(e)) {
        uploads.update(e.key, { replaces: dishes.get(e.item)?.photo?.id ?? null });
      }
    }
  }

  const ended = menu?.onboarding === "ended";
  const terms =
    ticked && entries.every((e) => ticked.files.includes(e.file)) ? ticked.value : EMPTY_TERMS;
  const said = photoTerms(api, ended, terms);
  const ready = entries.filter((e) => e.status === "ready").length;
  // What keeps Save off, in words.
  const missing: MessageKey[] = [
    ...(entries.some((e) => e.status !== "ready" && e.status !== "failed")
      ? ["photo.wait" as const]
      : []),
    ...(entries.some((e) => e.status === "failed") ? ["photo.error.failed_pick" as const] : []),
    ...(entries.some((e) => !dishOf(e)) ? ["photo.page.need_dish" as const] : []),
    ...(twice.size > 0 ? ["photo.page.need_own" as const] : []),
    ...("errors" in said ? Object.values(said.errors) : []),
  ];

  function picked(event: ChangeEvent<HTMLInputElement>, item: string) {
    const files = [...(event.target.files ?? [])];
    event.target.value = "";
    if (files.length === 0) return;
    setNotice(null);
    if (entries.length + files.length > MAX_PHOTOS) {
      setProblem("photo.page.too_many");
      return;
    }
    setProblem(null);
    const [first] = uploads.add(files, item);
    if (item) setNewKey(first ?? null);
  }

  async function save(current: Menu) {
    if ("errors" in said) return;
    setProblem(null);
    setNotice(null);
    setTermsErrors({});
    for (const e of entries) uploads.update(e.key, { refused: null });
    const sent = entries;
    setBusy(true);
    try {
      const result = await menuApi(client, api, rid, request.requestId).savePhotos({
        ...said.body,
        photos: sent.map((e) => ({
          item_id: e.item,
          replaces: e.replaces ?? null,
          asset_id: e.asset as string,
        })),
      });
      if (result.ok) {
        uploads.remove(sent.map((e) => e.key));
        // A dish chosen before the menu is read again waits for it.
        setOutdated(current);
        setTicked(null);
        setNotice(
          savedKey(current.live_state, api === "restaurant" ? "save.not_live" : "photo.saved"),
        );
        setSaved((n) => n + 1);
        reload();
        return;
      }
      // The `photos[i].field` errors, by the file they are about.
      const about = Object.entries(result.errors ?? {}).flatMap(([field, code]) => {
        const found = /^photos\[(\d+)\]\.(\w+)$/.exec(field);
        const entry = found ? sent[Number(found[1])] : undefined;
        return entry ? [{ key: entry.key, field: found?.[2], code }] : [];
      });
      if (result.status === 409 && result.code === "photo_changed") {
        for (const { key } of about) {
          uploads.update(key, { conflict: true, replaces: undefined });
        }
        setOutdated(current);
        reload();
      } else if (result.status === 409 && result.code === "photo_original_exists") {
        for (const { key } of about) {
          uploads.update(key, { refused: "photo.error.original_exists" });
        }
      } else if (result.status === 422 && result.errors) {
        for (const { key, field, code } of about) {
          if (field === "asset_id") uploads.update(key, { status: "failed", code });
          else if (code === "duplicate") uploads.update(key, { refused: "photo.page.duplicate" });
          else uploads.update(key, { refused: "photo.page.item_unknown" });
        }
        const ofTerms: PhotoTermsErrors = {
          ...(result.errors["confirmed"] ? { confirmed: "photo.error.tick" } : {}),
          ...(result.errors["source"] ? { source: "photo.error.source" } : {}),
          ...(result.errors["checklist"] ? { checklist: "photo.error.checklist" } : {}),
        };
        setTermsErrors(ofTerms);
        if (about.length === 0 && Object.keys(ofTerms).length === 0) {
          setProblem("auth.error.generic");
        }
        reload();
      } else if (result.status === 409) {
        setProblem(CONFLICT_MESSAGE[result.code ?? ""] ?? "auth.error.generic");
        reload();
      } else {
        setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
      }
      setToError((n) => n + 1);
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div ref={root} className="menu-item-form photos-page">
      <h2>{t("photo.page.title")}</h2>
      <LoadGate load={load} retry={retry}>
        {(current) =>
          readOnly ? null : !can("photo") ? (
            <p role="alert" className="auth-error">
              {t("item.error.forbidden")}
            </p>
          ) : dishes.size === 0 ? (
            <p>{t("photo.page.no_dishes")}</p>
          ) : (
            <>
              {request.bar}
              {problem ? (
                <p role="alert" className="auth-error">
                  {t(problem)}
                </p>
              ) : null}
              {conflicts.length > 0 ? (
                <p role="alert" className="auth-error">
                  {t("photo.page.conflict", {
                    dishes: conflicts.map((e) => nameOf(dishes.get(e.item))).join(", "),
                  })}
                </p>
              ) : null}
              {/* Always there, so that what appears in it is announced. */}
              <p role="status" className="shell-ok">
                {notice ? t(notice) : null}
              </p>
              <fieldset className="menu-lock" disabled={request.locked}>
                <button
                  ref={addButton}
                  type="button"
                  className="auth-primary"
                  // A file added during a Save could be for a dish it is saving.
                  disabled={busy}
                  onClick={() => many.current?.click()}
                >
                  {t("photo.page.add")}
                </button>
                <input
                  ref={many}
                  type="file"
                  multiple
                  hidden
                  accept={PICTURE_TYPES}
                  onChange={(e) => picked(e, "")}
                />
                <input
                  ref={one}
                  type="file"
                  hidden
                  accept={PICTURE_TYPES}
                  onChange={(e) => picked(e, pickFor.current)}
                />
                <p role="status" className="auth-hint">
                  {entries.length > 0
                    ? t("photo.page.progress", {
                        ready: String(ready),
                        total: String(entries.length),
                      })
                    : null}
                </p>
                {entries.length > 0 ? (
                  <form
                    className="photos-new"
                    noValidate
                    onSubmit={(event) => {
                      event.preventDefault();
                      void save(current);
                    }}
                  >
                    <fieldset className="menu-lock" disabled={busy}>
                      <h3>{t("photo.page.new", { count: String(entries.length) })}</h3>
                      <ul className="photos-list">
                        {entries.map((entry) => (
                          <NewRow
                            key={entry.key}
                            api={api}
                            rid={rid}
                            entry={entry}
                            value={dishOf(entry)}
                            categories={categories}
                            duplicate={twice.has(entry.key)}
                            theirs={conflicts.includes(entry) ? dishes.get(entry.item) : undefined}
                            fallback={addButton}
                            onDish={(item) =>
                              uploads.update(entry.key, {
                                item,
                                replaces: undefined,
                                refused: null,
                                conflict: false,
                              })
                            }
                            onRetry={() => uploads.retry(entry)}
                            onDrop={() => {
                              if (problem === "photo.page.too_many") setProblem(null);
                              uploads.remove([entry.key]);
                            }}
                          />
                        ))}
                      </ul>
                      <PhotoTerms
                        api={api}
                        ended={ended}
                        count={entries.length}
                        value={terms}
                        errors={termsErrors}
                        onChange={(value) => {
                          setTermsErrors({});
                          // An original photo of the restaurant may replace an original one.
                          if (value.source === "restaurant_original") {
                            for (const e of entries) {
                              if (e.refused === "photo.error.original_exists") {
                                uploads.update(e.key, { refused: null });
                              }
                            }
                          }
                          setTicked({ files: entries.map((e) => e.file), value });
                        }}
                      />
                      <button
                        type="submit"
                        className="auth-primary"
                        disabled={busy || !fresh || missing.length > 0}
                      >
                        {t("item.save")}
                      </button>
                    </fieldset>
                    {missing.map((key) => (
                      <p key={key} className="auth-hint">
                        {t(key)}
                      </p>
                    ))}
                  </form>
                ) : null}
                {categories.map((category) => (
                  <section key={category.id} aria-labelledby={`photos-${category.id}`}>
                    <h3 id={`photos-${category.id}`}>{category.name}</h3>
                    <ul className="photos-list">
                      {category.items.map((item) => (
                        <li key={item.id} className="photos-row">
                          <div className="photos-thumb">
                            {item.photo ? (
                              <PhotoPicture
                                api={api}
                                rid={rid}
                                versionId={item.photo.id}
                                dish={nameOf(item)}
                                thumb
                              />
                            ) : (
                              <span className="menu-card-blank" aria-hidden="true" />
                            )}
                          </div>
                          <div className="photos-about">
                            <p>{nameOf(item)}</p>
                            {item.photo?.state === "waiting" ? (
                              <p className="auth-hint">{t("photo.waiting")}</p>
                            ) : null}
                            {item.photo?.state === "changes_requested" ? (
                              <div role="note" className="menu-review-comment">
                                <strong>{t("photo.changes_requested")}</strong>
                                {item.photo.comment ? <p>{item.photo.comment}</p> : null}
                              </div>
                            ) : null}
                            <button
                              type="button"
                              className="auth-link-button"
                              disabled={busy}
                              aria-label={t(
                                item.photo ? "photo.page.change_for" : "photo.page.add_for",
                                { dish: nameOf(item) },
                              )}
                              onClick={() => {
                                pickFor.current = item.id;
                                one.current?.click();
                              }}
                            >
                              {t(item.photo ? "photo.change" : "photo.add")}
                            </button>
                          </div>
                        </li>
                      ))}
                    </ul>
                  </section>
                ))}
              </fieldset>
            </>
          )
        }
      </LoadGate>
    </div>
  );
}

// One picked file: its picture, where the upload stands and the dish it is for.
function NewRow({
  api,
  rid,
  entry,
  value,
  categories,
  duplicate,
  theirs,
  fallback,
  onDish,
  onRetry,
  onDrop,
}: {
  api: MenuApiKind;
  rid: string;
  entry: NewPhoto;
  value: string;
  categories: Menu["categories"];
  duplicate: boolean;
  // The dish, when someone else changed its photo.
  theirs: MenuItem | undefined;
  // Takes the focus when the last file goes.
  fallback: RefObject<HTMLButtonElement | null>;
  onDish: (item: string) => void;
  onRetry: () => void;
  onDrop: () => void;
}) {
  const t = useT();
  const id = useId();
  const row = useRef<HTMLLIElement>(null);
  const select = useRef<HTMLSelectElement>(null);
  const { file, status } = entry;
  const dish = categories.flatMap((c) => c.items).find((i) => i.id === value)?.name || file.name;
  const error = duplicate ? "photo.page.duplicate" : entry.refused;
  const failure =
    status === "failed"
      ? t(entry.code === "not_ready" ? "photo.error.not_ready" : uploadErrorKey(entry.code ?? ""))
      : null;

  return (
    <li
      ref={row}
      className="photos-row"
      data-key={entry.key}
      // A Save was refused because of this file or its dish.
      data-question={entry.conflict || status === "failed" ? true : undefined}
    >
      <div className="photos-thumb">
        {NOT_A_PICTURE.has(entry.code ?? "") ? null : <FileThumbnail file={file} dish={dish} />}
      </div>
      <div className="photos-about">
        <p id={`${id}-name`} className="menu-file-name">
          {file.name}
        </p>
        {failure ? (
          <>
            <p role="alert" className="auth-error">
              {failure}
            </p>
            <button
              type="button"
              className="auth-link-button"
              aria-describedby={`${id}-name`}
              onClick={() => {
                select.current?.focus();
                onRetry();
              }}
            >
              {t("upload.try_again")}
            </button>
          </>
        ) : (
          <p className="auth-hint">
            {status === "waiting" ? t("photo.page.queued") : null}
            {status === "uploading" ? t("upload.uploading") : null}
            {status === "checking"
              ? t(entry.slow ? "upload.still_checking" : "upload.checking")
              : null}
            {status === "ready" ? t("upload.ready") : null}
          </p>
        )}
        <div className="auth-field">
          <label htmlFor={id}>{t("photo.page.dish", { file: file.name })}</label>
          <select
            ref={select}
            id={id}
            value={value}
            onChange={(e) => onDish(e.target.value)}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? `${id}-error` : undefined}
          >
            <option value="">{t("photo.page.choose")}</option>
            {categories.map((category) => (
              <optgroup key={category.id} label={category.name}>
                {category.items.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name || t("menu.item.untitled")}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
          {error ? (
            <p id={`${id}-error`} className="auth-error auth-field-error">
              {t(error)}
            </p>
          ) : null}
        </div>
        {theirs ? (
          theirs.photo ? (
            <figure className="photos-theirs">
              <PhotoPicture
                api={api}
                rid={rid}
                versionId={theirs.photo.id}
                dish={theirs.name || t("menu.item.untitled")}
                thumb
              />
              <figcaption>{t("photo.theirs")}</figcaption>
            </figure>
          ) : (
            <p className="auth-hint">{t("photo.page.removed_theirs")}</p>
          )
        ) : null}
        <button
          type="button"
          className="auth-link-button"
          aria-describedby={`${id}-name`}
          onClick={() => {
            // The row goes away; the focus goes to its neighbour.
            const next = row.current?.nextElementSibling ?? row.current?.previousElementSibling;
            (next?.querySelector("select") ?? fallback.current)?.focus();
            onDrop();
          }}
        >
          {t("photo.discard")}
        </button>
      </div>
    </li>
  );
}
