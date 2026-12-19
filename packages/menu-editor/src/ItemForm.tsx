import { useId, useMemo, useState } from "react";
import type { FormEvent, ReactNode } from "react";
import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, useAuth } from "@menuly/auth-ui";
import { menuApi } from "./menuApi";
import type {
  DietaryClass,
  ItemContent,
  ItemContentRequest,
  Menu,
  MenuApiKind,
  MenuItem,
  PriceEntry,
} from "./menuApi";
import { useCan } from "./access";
import { useMenu } from "./useMenu";
import { AllergenField } from "./AllergenField";
import type { AllergenValue } from "./AllergenField";
import { PriceEditor, PriceFields } from "./PriceEditor";
import { buildPrices, pricesErrorsFrom, rowsFrom } from "./priceRows";
import type { PriceErrors, PriceMode, PriceRow } from "./priceRows";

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
  for (const [field, code] of Object.entries(errors)) {
    out[field.replace(/\[\d+\]$/, "")] = CONTENT_ERROR[code] ?? "item.error.invalid";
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

// An item of the menu: the governed content saved as a draft (nothing is approved or
// public in T7) and, for an existing item, its prices. A new item is created with its
// category, prices and first draft. `itemId` is absent for a new item.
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
  const [conflict, setConflict] = useState(false);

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
      <ItemFormBody
        key={`${load.generation}`}
        rid={rid}
        api={api}
        menu={load.menu}
        item={item}
        categoryId={categoryId}
        conflict={conflict}
        onConflict={() => {
          setConflict(true);
          reload();
        }}
        onClearConflict={() => setConflict(false)}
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
  conflict,
  onConflict,
  onClearConflict,
  reload,
  onSaved,
}: {
  rid: string;
  api: MenuApiKind;
  menu: Menu;
  item: MenuItem | undefined;
  categoryId: string | undefined;
  conflict: boolean;
  onConflict: () => void;
  onClearConflict: () => void;
  reload: () => void;
  onSaved?: (itemId: string) => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const can = useCan(api, rid);
  const calls = menuApi(client, api, rid);
  const [values, setValues] = useState<Values>(() => valuesOf(item?.draft?.content));
  const [category, setCategory] = useState(
    () =>
      (menu.categories.some((c) => c.id === categoryId) ? categoryId : menu.categories[0]?.id) ??
      "",
  );
  const [priceMode, setPriceMode] = useState<PriceMode>("listed");
  const [rows, setRows] = useState<PriceRow[]>(() => rowsFrom([]));
  const [priceErrors, setPriceErrors] = useState<PriceErrors>({});
  const [errors, setErrors] = useState<Record<string, MessageKey>>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [notice, setNotice] = useState<MessageKey | null>(null);
  const [busy, setBusy] = useState(false);
  // The draft this form edits: its ID and version change with each save.
  const [draft, setDraft] = useState(() => item?.draft ?? null);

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
  const mayEdit = creating ? can("create_item") : can("draft");
  const set = (patch: Partial<Values>) => setValues((v) => ({ ...v, ...patch }));
  const err = (field: string) => (errors[field] ? t(errors[field]) : null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setErrors({});
    setPriceErrors({});
    setProblem(null);
    setNotice(null);
    onClearConflict();
    const content = contentOf(values);
    let body;
    if (creating) {
      const built = buildPrices(priceMode, rows);
      if ("errors" in built) {
        setPriceErrors(built.errors);
        return;
      }
      body = built.body;
    }
    setBusy(true);
    try {
      const result =
        creating && body
          ? await calls.createItem({
              category_id: category,
              price_mode: body.price_mode,
              prices: body.prices,
              content,
            })
          : await calls.saveDraft((item as MenuItem).id, {
              action: "save_draft",
              draft_id: draft?.revision_id ?? null,
              version: draft?.version ?? null,
              content,
            });
      if (result.ok) {
        if (creating) {
          setNotice("item.created");
          onSaved?.((result.data as MenuItem).id);
        } else {
          setDraft((result.data as NonNullable<MenuItem["draft"]>) ?? draft);
          setNotice("item.saved");
        }
      } else if (result.status === 422 && result.errors) {
        const prices = Object.fromEntries(
          Object.entries(result.errors).filter(
            ([f]) => f.startsWith("prices") || f === "price_mode",
          ),
        );
        setPriceErrors(pricesErrorsFrom(prices));
        const found = contentErrors(
          Object.fromEntries(Object.entries(result.errors).filter(([f]) => !(f in prices))),
        );
        setErrors(found);
        if (Object.keys(found).length + Object.keys(prices).length === 0)
          setProblem("auth.error.generic");
      } else if (result.status === 409) {
        onConflict();
      } else {
        setProblem(result.status === 403 ? "item.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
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
    </>
  );

  return (
    <>
      {mayEdit ? (
        <form className="shell-panel" onSubmit={(event) => void submit(event)} noValidate>
          {!creating ? <p className="menu-badge">{t("menu.item.draft")}</p> : null}
          {conflict ? (
            <p role="alert" className="auth-error">
              {t("item.error.version_conflict")}
            </p>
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
          <button type="submit" className="auth-primary" disabled={busy}>
            {t(creating ? "item.create" : "item.save_draft")}
          </button>
        </form>
      ) : (
        <p role="alert" className="auth-error">
          {t("item.error.forbidden")}
        </p>
      )}
      {item && priceValue && can("price") ? (
        <PriceEditor
          value={savedPrices?.value ?? priceValue}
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
      ) : null}
    </>
  );
}
