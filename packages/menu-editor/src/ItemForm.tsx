import { useEffect, useId, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import type { components } from "@menuly/api-client";
import { useReadOnly } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, useAuth } from "@menuly/auth-ui";
import { menuApi } from "./menuApi";
import type {
  DietaryClass,
  ItemContent,
  ItemContentRequest,
  Draft,
  Menu,
  MenuApiKind,
  MenuItem,
  PriceEntry,
} from "./menuApi";
import { useCan } from "./access";
import { savedKey } from "./savedKey";
import { useMenu } from "./useMenu";
import { AllergenField } from "./AllergenField";
import {
  DetailsFields,
  detailError,
  detailsContent,
  detailsOf,
  hasDetails,
  isDetailField,
} from "./DetailsFields";
import type { DetailsValues } from "./DetailsFields";
import type { AllergenValue } from "./AllergenField";
import { PriceEditor, PriceFields } from "./PriceEditor";
import { buildPrices, pricesErrorsFrom, rowsFrom } from "./priceRows";
import type { PriceErrors, PriceMode, PriceRow } from "./priceRows";
import { OfferEditor } from "./OfferEditor";
import { buildOffers, isOfferField, offerErrorsFrom, offerValuesOf } from "./offers";
import type { OfferErrors, OfferValues } from "./offers";
import { attributesChanged } from "./dietary";
import { WithdrawRevision } from "./WithdrawRevision";
import { StateBadge } from "./StateBadge";
import { useChangeRequest } from "./useChangeRequest";
import { CONFLICT_MESSAGE, PROBLEM_MESSAGE, RELOADING, photoErrorsFrom } from "./revisionErrors";
import { uploading } from "./FileField";
import { NO_PHOTO_CHANGE, PhotoField } from "./PhotoField";
import type { PhotoValue } from "./PhotoField";
import { PhotoTerms } from "./PhotoTerms";
import { EMPTY_TERMS, photoTerms } from "./photoTerms";
import type { PhotoTermsErrors, PhotoTermsValue } from "./photoTerms";

// What a save says after someone else changed the dish's photo.
const PHOTO_CONFLICTS = new Set<MessageKey>([
  "photo.error.changed",
  "photo.error.changed_removed",
  "photo.error.changed_remove",
  "photo.error.already_removed",
]);

const DIETARY: DietaryClass[] = ["veg", "non_veg", "egg"];

const CONTENT_ERROR: Record<string, MessageKey> = {
  name_required: "item.error.name_required",
  too_long: "item.error.too_long",
  control_character: "item.error.control_character",
  dietary_conflict: "item.error.dietary_conflict",
  vegan_conflict: "item.error.vegan_conflict",
  ingredient_invalid: "item.error.ingredient_invalid",
  ingredient_duplicate: "item.error.ingredient_duplicate",
  allergen_codes_required: "item.error.allergen_codes_required",
};

// A 422 `errors` map (field name to code) as one message per field group; the fields
// "ingredients_en[2]" and "allergen_codes[0]" belong to their list.
function contentErrors(errors: Record<string, string>): Record<string, MessageKey> {
  const out: Record<string, MessageKey> = {};
  for (const [sent, code] of Object.entries(errors)) {
    const field = sent.replace(/\[\d+\]$/, "");
    out[field] = isDetailField(field)
      ? detailError(field, code)
      : (CONTENT_ERROR[code] ?? "item.error.invalid");
  }
  return out;
}

interface Values {
  name: string;
  description: string;
  portion: string;
  ingredients: string;
  dietary: DietaryClass | "";
  jain: boolean;
  vegan: boolean;
  allergens: AllergenValue;
  offers: OfferValues;
  details: DetailsValues;
}

function valuesOf(c: ItemContent | undefined): Values {
  return {
    name: c?.name_en ?? "",
    description: c?.description_en ?? "",
    portion: c?.portion_en ?? "",
    ingredients: (c?.ingredients_en ?? []).join("\n"),
    dietary: c?.dietary_class ?? "",
    jain: c?.jain_friendly ?? false,
    vegan: c?.vegan ?? false,
    allergens: { state: c?.allergen_state ?? "not_provided", codes: c?.allergen_codes ?? [] },
    offers: offerValuesOf(c),
    details: detailsOf(c),
  };
}

function contentOf(v: Values): ItemContentRequest {
  const text = (s: string) => (s.trim() === "" ? null : s.trim());
  return {
    name_en: v.name.trim(),
    description_en: text(v.description),
    portion_en: text(v.portion),
    ingredients_en: v.ingredients
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line !== ""),
    dietary_class: v.dietary === "" ? null : v.dietary,
    jain_friendly: v.jain,
    vegan: v.vegan,
    allergen_state: v.allergens.state,
    allergen_codes: v.allergens.codes,
    ...detailsContent(v.details),
  };
}

function findItem(menu: Menu, iid: string): MenuItem | undefined {
  for (const category of menu.categories) {
    const found = category.items.find((item) => item.id === iid);
    if (found) return found;
  }
  return undefined;
}

function TextArea({
  label,
  value,
  onChange,
  error,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  error?: string | null;
}) {
  const id = useId();
  return (
    <div className="auth-field">
      <label htmlFor={id}>{label}</label>
      <textarea
        id={id}
        rows={3}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
      />
      {error ? <p className="auth-error auth-field-error">{error}</p> : null}
    </div>
  );
}

// An item of the menu: the governed content with one Save and, for an existing item, its
// prices. The restaurant's Save is approved at once; the team's is a draft while the menu
// is in onboarding (D-116, D-143). A new item is created with its category, prices and
// first version. `itemId` is absent for a new item.
export function ItemForm({
  rid,
  api,
  itemId,
  categoryId,
  backTo,
  onSaved,
}: {
  rid: string;
  api: MenuApiKind;
  itemId?: string;
  categoryId?: string;
  backTo: string;
  onSaved?: (itemId: string) => void;
}) {
  const t = useT();
  const { load, reload, retry } = useMenu(api, rid);
  // What happened to the item, kept across the reads that follow an action or a refusal.
  const [flash, setFlash] = useState<{ key: MessageKey; ok: boolean } | null>(null);

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("item.load_failed")}
        </p>
        <button type="button" className="auth-link-button" onClick={retry}>
          {t("common.retry")}
        </button>
      </>
    );
  }
  const item = itemId === undefined ? undefined : findItem(load.menu, itemId);
  if (itemId !== undefined && item === undefined) return <p role="alert">{t("item.not_found")}</p>;

  return (
    <div className="menu-item-form">
      <p>
        <Link to={backTo}>{t("item.back")}</Link>
      </p>
      <h2>{t(item ? "item.title_edit" : "item.title_new")}</h2>
      {flash ? (
        <p role={flash.ok ? "status" : "alert"} className={flash.ok ? "shell-ok" : "auth-error"}>
          {t(flash.key)}
        </p>
      ) : null}
      <ItemFormBody
        key={`${load.generation}`}
        rid={rid}
        api={api}
        menu={load.menu}
        item={item}
        categoryId={categoryId}
        onFlash={setFlash}
        reload={reload}
        {...(onSaved ? { onSaved } : {})}
      />
    </div>
  );
}

function ItemFormBody({
  rid,
  api,
  menu,
  item,
  categoryId,
  onFlash,
  reload,
  onSaved,
}: {
  rid: string;
  api: MenuApiKind;
  menu: Menu;
  item: MenuItem | undefined;
  categoryId: string | undefined;
  onFlash: (flash: { key: MessageKey; ok: boolean } | null) => void;
  reload: () => void;
  onSaved?: (itemId: string) => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const readOnly = useReadOnly() && api === "restaurant";
  const request = useChangeRequest(api, rid, menu.onboarding);
  const calls = menuApi(client, api, rid, request.requestId);
  // The form starts from the open revision, otherwise from the approved one.
  const start = item?.draft?.content ?? item?.approved?.content;
  const [values, setValues] = useState<Values>(() => valuesOf(start));
  const [category, setCategory] = useState(
    () =>
      (menu.categories.some((c) => c.id === categoryId) ? categoryId : menu.categories[0]?.id) ??
      "",
  );
  const [detailsOpen, setDetailsOpen] = useState(() => hasDetails(detailsOf(start)));
  const [priceMode, setPriceMode] = useState<PriceMode>("listed");
  const [rows, setRows] = useState<PriceRow[]>(() => rowsFrom([]));
  const [priceErrors, setPriceErrors] = useState<PriceErrors>({});
  const [errors, setErrors] = useState<Record<string, MessageKey>>({});
  const [offerErrors, setOfferErrors] = useState<OfferErrors>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [notice, setNotice] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  // Someone else saved since the form was opened; what is typed stays on the screen.
  const [stale, setStale] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  // The draft this form edits: its ID and version change with each save.
  const [draft, setDraft] = useState(() => item?.draft ?? null);
  // The photo the dish shows, which a Save says it replaces.
  const [shownPhoto, setShownPhoto] = useState(() => item?.photo ?? null);
  const [photo, setPhoto] = useState<PhotoValue>(NO_PHOTO_CHANGE);
  // What was ticked holds for the file it was ticked for only.
  const [ticked, setTicked] = useState<{ file: File; value: PhotoTermsValue } | null>(null);
  const terms = ticked && ticked.file === photo.pick?.file ? ticked.value : EMPTY_TERMS;
  const [photoError, setPhotoError] = useState<MessageKey | null>(null);
  const [originalError, setOriginalError] = useState<MessageKey | null>(null);
  const [termsErrors, setTermsErrors] = useState<PhotoTermsErrors>({});
  const [conflict, setConflict] = useState(false);
  // Messages about the photo's files end with those files.
  const files = [photo.pick?.id, photo.original?.id, photo.remove].join();
  const [messagesFor, setMessagesFor] = useState({ files, photo });
  if (files !== messagesFor.files) {
    const was = messagesFor.photo;
    setMessagesFor({ files, photo });
    setPhotoError(null);
    setOriginalError(null);
    setTermsErrors({});
    // A conflict message ends when the file it spoke of is not used any more, or a
    // removal is chosen again. Showing their photo also undoes a removal: that stays.
    const changed = (was.pick && !photo.pick) || (!was.remove && photo.remove);
    if (problem === "photo.error.failed_pick") setProblem(null);
    if (changed && problem && PHOTO_CONFLICTS.has(problem)) setProblem(null);
  }
  // Raised when a Save finds the photo in error: the focus goes to the first such field.
  const [toError, setToError] = useState(0);
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    if (toError) form.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [toError]);
  const ended = menu.onboarding === "ended";

  // One object per read of the item: the price editor starts again from a new one only.
  const priceValue = useMemo(
    () => (item ? { priceMode: item.price_mode, prices: item.prices } : null),
    [item],
  );
  // A price save answers with the item's version and stored entries: the next save carries
  // them, so kept entries keep their IDs. Reading the menu again would reset the draft
  // fields being typed above.
  const [savedPrices, setSavedPrices] = useState<{
    value: { priceMode: PriceMode; prices: PriceEntry[] };
    version: number;
  } | null>(null);
  const creating = item === undefined;
  const mayPhoto = can("photo");
  const fileBusy = uploading(photo.pick) || uploading(photo.original);
  const state = draft?.state;
  const mayEdit = can(creating ? "create_item" : "edit_content");
  const set = (patch: Partial<Values>) => setValues((v) => ({ ...v, ...patch }));
  const err = (field: string) => (errors[field] ? t(errors[field]) : null);

  const offerPrices = savedPrices?.value.prices ?? item?.prices ?? [];
  const offersAllowed =
    !creating && (savedPrices?.value.priceMode ?? item?.price_mode) === "listed";
  const currentContent = contentOf(values);
  // Approving Jain-friendly or Vegan content needs the dietary permission (D-16); the
  // team's draft during onboarding is not approved, so the server decides for the team.
  // Diet and allergen details entered by Menuly wait for the restaurant (D-117).
  const unconfirmed = (draft ?? item?.approved)?.dietary_state === "needed";
  const mayConfirm = api === "restaurant" && can("dietary");
  const needsAttributes =
    api === "restaurant" &&
    attributesChanged(item?.approved?.content, currentContent) &&
    !can("dietary");

  // A refused request: the field errors, or what changed under the person.
  function refused(
    result: {
      status: number;
      code?: string | undefined;
      errors?: Record<string, string> | undefined;
    },
    ids: string[],
  ) {
    if (result.status === 422 && result.errors) {
      const all = result.errors;
      const prices = Object.fromEntries(
        Object.entries(all).filter(([f]) => f.startsWith("prices") || f === "price_mode"),
      );
      setPriceErrors(pricesErrorsFrom(prices));
      const offers = offerErrorsFrom(all, ids);
      setOfferErrors(offers);
      const found = contentErrors(
        Object.fromEntries(
          Object.entries(all).filter(
            ([f]) => !(f in prices) && !isOfferField(f) && !f.startsWith("photo."),
          ),
        ),
      );
      setErrors(found);
      if (Object.keys(found).some(isDetailField)) setDetailsOpen(true);
      const ofPhoto = photoErrorsFrom(all);
      setPhotoError(ofPhoto.field);
      setOriginalError(ofPhoto.original);
      setTermsErrors(ofPhoto.terms);
      const inPhoto = ofPhoto.field || ofPhoto.original || Object.keys(ofPhoto.terms).length > 0;
      if (inPhoto) setToError((n) => n + 1);
      const shown =
        Object.keys(found).length + Object.keys(prices).length + Object.keys(offers).length;
      if (shown === 0 && !inPhoto) setProblem("auth.error.generic");
    } else if (result.status === 422 && result.code && PROBLEM_MESSAGE[result.code]) {
      setProblem(PROBLEM_MESSAGE[result.code] as MessageKey);
    } else if (result.status === 409) {
      const code = result.code ?? "version_conflict";
      const message = CONFLICT_MESSAGE[code] ?? "item.error.version_conflict";
      if (RELOADING.has(code) || CONFLICT_MESSAGE[code] === undefined) {
        onFlash({ key: message, ok: false });
        reload();
      } else setProblem(message);
    } else {
      setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
    }
  }

  // The `photo` of the request: undefined leaves it as it is, null says that something
  // about it is still missing.
  function photoBody(): components["schemas"]["DishPhotoRequest"] | undefined | null {
    const { pick, original, remove } = photo;
    const replaces = shownPhoto?.id ?? null;
    if (!mayPhoto) return undefined;
    if (remove) return { replaces, asset_id: null };
    if (!pick) return undefined;
    if (pick.status === "failed" || original?.status === "failed") {
      setProblem("photo.error.failed_pick");
      setToError((n) => n + 1);
      return null;
    }
    const said = photoTerms(api, ended, terms);
    if ("errors" in said) {
      setTermsErrors(said.errors);
      setToError((n) => n + 1);
      return null;
    }
    return {
      replaces,
      asset_id: pick.asset as string,
      ...(original?.asset ? { original_asset_id: original.asset } : {}),
      ...said.body,
    };
  }

  // Someone else changed the photo: theirs is shown, and what was typed and picked stays.
  // A removal was of another photo, so it has to be chosen again.
  async function showTheirPhoto(iid: string) {
    const read = await calls.getMenu();
    const found = read.data ? findItem(read.data, iid) : undefined;
    if (!read.ok || !found) {
      setProblem("auth.error.generic");
      return;
    }
    setShownPhoto(found.photo);
    setConflict(true);
    if (photo.remove) {
      setPhoto((v) => ({ ...v, remove: false }));
      setProblem(found.photo ? "photo.error.changed_remove" : "photo.error.already_removed");
    } else {
      setProblem(found.photo ? "photo.error.changed" : "photo.error.changed_removed");
    }
  }

  async function save() {
    setErrors({});
    setPriceErrors({});
    setOfferErrors({});
    setProblem(null);
    setNotice(null);
    setStale(false);
    setPhotoError(null);
    setOriginalError(null);
    setTermsErrors({});
    onFlash(null);
    let content = currentContent;
    let body;
    let ids: string[] = [];
    if (creating) {
      const built = buildPrices(priceMode, rows);
      if ("errors" in built) {
        setPriceErrors(built.errors);
        return;
      }
      body = built.body;
    } else {
      const built = offersAllowed
        ? buildOffers(offerPrices, values.offers)
        : { offers: [], ids: [], from: null, to: null };
      if ("errors" in built) {
        setOfferErrors(built.errors);
        return;
      }
      ids = built.ids;
      content = {
        ...content,
        offers: built.offers,
        offer_valid_from: built.from,
        offer_valid_to: built.to,
      };
    }
    const newPhoto = photoBody();
    if (newPhoto === null) return;
    const withPhoto = newPhoto ? { photo: newPhoto } : {};
    setBusy(true);
    // The dish is read again: the form stays off until the new one takes its place.
    let rereading = false;
    const readAgain = () => {
      rereading = true;
      reload();
    };
    try {
      const result =
        creating && body
          ? await calls.createItem({
              category_id: category,
              price_mode: body.price_mode,
              prices: body.prices,
              content,
              ...withPhoto,
            })
          : await calls.save((item as MenuItem).id, {
              draft_id: draft?.revision_id ?? null,
              version: draft?.version ?? null,
              approved_id: draft ? null : (item?.approved?.revision_id ?? null),
              content,
              ...(unconfirmed && mayConfirm && confirmed ? { dietary_confirmed: true } : {}),
              ...withPhoto,
            });
      if (result.ok) {
        // Until a Save succeeds, their photo stays in sight beside the picked one.
        setConflict(false);
        if (creating) {
          setNotice(
            savedKey(menu.live_state, api === "restaurant" ? "save.not_live" : "item.created"),
          );
          onSaved?.((result.data as MenuItem).id);
        } else if ((result.data as Draft | undefined)?.state === "approved") {
          onFlash({ key: savedKey(menu.live_state, "save.not_live"), ok: true });
          readAgain();
        } else if (newPhoto) {
          // Read again: the text may have kept the state it had.
          const state = (result.data as Draft | undefined)?.state;
          onFlash({ key: state === "draft" ? "item.saved" : "photo.saved", ok: true });
          readAgain();
        } else {
          setDraft((result.data as Draft | undefined) ?? draft);
          setNotice("item.saved");
        }
      } else if (!creating && result.status === 409 && result.code === "version_conflict") {
        setStale(true);
      } else if (!creating && result.status === 409 && result.code === "photo_changed") {
        await showTheirPhoto((item as MenuItem).id);
      } else {
        refused(result, ids);
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      if (!rereading) setBusy(false);
    }
  }

  if (creating && menu.categories.length === 0) return <p>{t("item.no_categories")}</p>;

  const veg = values.dietary === "veg";
  const dietaryProblem = err("jain_friendly") ?? err("vegan") ?? err("dietary_class");

  const fields: ReactNode = (
    <>
      {creating ? (
        <div className="auth-field">
          <label htmlFor="item-category">{t("item.category")}</label>
          <select id="item-category" value={category} onChange={(e) => setCategory(e.target.value)}>
            {menu.categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
      ) : null}
      <Field
        label={t("item.name")}
        value={values.name}
        onChange={(name) => set({ name })}
        autoComplete="off"
        maxLength={200}
        error={err("name_en")}
      />
      <TextArea
        label={t("item.description")}
        value={values.description}
        onChange={(description) => set({ description })}
        error={err("description_en")}
      />
      <Field
        label={t("item.portion")}
        value={values.portion}
        onChange={(portion) => set({ portion })}
        autoComplete="off"
        maxLength={160}
        error={err("portion_en")}
      />
      <TextArea
        label={t("item.ingredients")}
        value={values.ingredients}
        onChange={(ingredients) => set({ ingredients })}
        error={err("ingredients_en")}
      />
      <div className="auth-field">
        <label htmlFor="item-dietary">{t("item.dietary")}</label>
        <select
          id="item-dietary"
          value={values.dietary}
          onChange={(e) => {
            const dietary = e.target.value as Values["dietary"];
            set(dietary === "veg" ? { dietary } : { dietary, jain: false, vegan: false });
          }}
        >
          <option value="">{t("item.dietary.none")}</option>
          {DIETARY.map((d) => (
            <option key={d} value={d}>
              {t(`dietary.${d}` as MessageKey)}
            </option>
          ))}
        </select>
        <label className="menu-choice">
          <input
            type="checkbox"
            checked={values.jain}
            disabled={!veg}
            onChange={(e) => set({ jain: e.target.checked })}
          />
          {t("item.jain")}
        </label>
        <label className="menu-choice">
          <input
            type="checkbox"
            checked={values.vegan}
            disabled={!veg}
            onChange={(e) => set({ vegan: e.target.checked })}
          />
          {t("item.vegan")}
        </label>
        <p className="auth-hint">{t("item.dietary_hint")}</p>
        {dietaryProblem ? <p className="auth-error auth-field-error">{dietaryProblem}</p> : null}
      </div>
      <AllergenField
        value={values.allergens}
        onChange={(allergens) => set({ allergens })}
        error={err("allergen_codes") ?? err("allergen_state")}
      />
      <DetailsFields
        value={values.details}
        onChange={(patch) => setValues((v) => ({ ...v, details: { ...v.details, ...patch } }))}
        errors={errors}
        menu={menu}
        itemId={item?.id}
        open={detailsOpen}
        onOpen={setDetailsOpen}
      />
    </>
  );

  const shownItem = item ? { ...item, draft } : undefined;

  return (
    <>
      {request.bar}
      {mayEdit ? (
        <>
          <form
            ref={form}
            className="shell-panel"
            onSubmit={(event) => {
              event.preventDefault();
              void save();
            }}
            noValidate
          >
            {shownItem ? <StateBadge item={shownItem} /> : null}
            {state === "changes_requested" && draft?.review_comment ? (
              <div role="note" className="menu-review-comment">
                <strong>{t("item.changes_requested")}</strong>
                <p>{draft.review_comment}</p>
              </div>
            ) : null}
            {problem ? (
              <p role="alert" className="auth-error">
                {t(problem)}
              </p>
            ) : null}
            {notice ? (
              <p role="status" className="shell-ok">
                {t(notice)}
              </p>
            ) : null}
            {stale ? (
              <div role="alert" className="auth-error">
                <p>{t("save.stale")}</p>
                <button type="button" className="auth-link-button" onClick={reload}>
                  {t("save.load_latest")}
                </button>
              </div>
            ) : null}
            <fieldset className="menu-lock" disabled={request.locked}>
              {fields}
              {creating ? (
                <PriceFields
                  mode={priceMode}
                  rows={rows}
                  errors={priceErrors}
                  onMode={setPriceMode}
                  onRows={setRows}
                />
              ) : null}
              {offersAllowed && offerPrices.length > 0 ? (
                <OfferEditor
                  prices={offerPrices}
                  value={values.offers}
                  errors={offerErrors}
                  onChange={(offers) => set({ offers })}
                />
              ) : null}
              {mayPhoto ? (
                <>
                  <PhotoField
                    api={api}
                    rid={rid}
                    dish={values.name.trim() || t("item.title_new")}
                    photo={shownPhoto}
                    value={photo}
                    onChange={setPhoto}
                    error={photoError ? t(photoError) : null}
                    originalError={originalError ? t(originalError) : null}
                    conflict={conflict}
                  />
                  {photo.pick ? (
                    <PhotoTerms
                      api={api}
                      ended={ended}
                      value={terms}
                      errors={termsErrors}
                      onChange={(value) => {
                        setTermsErrors({});
                        if (photo.pick) setTicked({ file: photo.pick.file, value });
                      }}
                    />
                  ) : null}
                </>
              ) : null}
              {unconfirmed ? (
                <div className="auth-field">
                  <p className="auth-hint">{t("dietary.unconfirmed")}</p>
                  {mayConfirm ? (
                    <label className="menu-choice">
                      <input
                        type="checkbox"
                        checked={confirmed}
                        onChange={(e) => setConfirmed(e.target.checked)}
                      />
                      {t("dietary.tick")}
                    </label>
                  ) : null}
                </div>
              ) : null}
              <div className="menu-actions">
                <button
                  type="submit"
                  className="auth-primary"
                  disabled={busy || needsAttributes || fileBusy}
                >
                  {t(creating ? "item.create" : "item.save")}
                </button>
              </div>
              {fileBusy ? <p className="auth-hint">{t("photo.wait")}</p> : null}
              {needsAttributes ? <p className="auth-hint">{t("item.needs_dietary")}</p> : null}
            </fieldset>
          </form>
          {shownItem && draft && menu.onboarding !== "waiting" ? (
            <WithdrawRevision
              api={api}
              rid={rid}
              draft={draft}
              onDone={(key) => {
                onFlash({ key, ok: true });
                reload();
              }}
              onConflict={(key) => {
                onFlash({ key, ok: false });
                reload();
              }}
            />
          ) : null}
        </>
      ) : readOnly ? null : (
        <p role="alert" className="auth-error">
          {t("item.error.forbidden")}
        </p>
      )}
      {item && priceValue && can("price") ? (
        <fieldset className="menu-lock" disabled={request.locked}>
          <PriceEditor
            value={savedPrices?.value ?? priceValue}
            dish={item.name || t("menu.item.untitled")}
            liveState={menu.live_state}
            onConflict={reload}
            onSave={async (body) => {
              const result = await calls.putPrices(item.id, {
                ...body,
                version: savedPrices?.version ?? item.version,
              });
              if (result.ok && result.data) {
                const { price_mode, prices, version } = result.data;
                setSavedPrices({ value: { priceMode: price_mode, prices }, version });
              }
              return result;
            }}
          />
        </fieldset>
      ) : null}
    </>
  );
}
