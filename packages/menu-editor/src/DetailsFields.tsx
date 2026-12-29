import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field } from "@menuly/auth-ui";
import type { ItemContent, ItemContentRequest, Menu } from "./menuApi";

// The details of a dish: cooking time, spice level, how many it serves, calories, a mark
// and "Pairs well with". All are optional; the restaurant types what it knows.

export interface DetailsValues {
  cook: string;
  spice: string;
  servesMin: string;
  servesMax: string;
  calories: string;
  highlight: string;
  pairs: string[];
}

export function detailsOf(c: ItemContent | undefined): DetailsValues {
  const text = (n: number | null | undefined) => (n == null ? "" : String(n));
  return {
    cook: text(c?.cook_minutes),
    spice: text(c?.spice_level),
    servesMin: text(c?.serves_min),
    servesMax: text(c?.serves_max),
    calories: text(c?.calories_kcal),
    highlight: c?.highlight ?? "",
    pairs: c?.pairs_with ?? [],
  };
}

export function hasDetails(v: DetailsValues): boolean {
  const { pairs, ...rest } = v;
  return pairs.length > 0 || Object.values(rest).some((value) => value !== "");
}

// Something that is not a whole number is sent as 0, which the server refuses at its field.
function numberOf(s: string): number | null {
  const value = s.trim();
  if (value === "") return null;
  return /^\d{1,4}$/.test(value) ? Number(value) : 0;
}

export function detailsContent(v: DetailsValues) {
  return {
    cook_minutes: numberOf(v.cook),
    spice_level: numberOf(v.spice),
    serves_min: numberOf(v.servesMin),
    serves_max: numberOf(v.servesMax),
    calories_kcal: numberOf(v.calories),
    highlight: v.highlight === "" ? null : v.highlight,
    pairs_with: v.pairs,
  } satisfies ItemContentRequest;
}

const DETAIL_ERRORS: Record<string, Record<string, MessageKey>> = {
  cook_minutes: { out_of_range: "item.error.cook_minutes" },
  spice_level: { out_of_range: "item.error.spice_level" },
  serves_min: { out_of_range: "item.error.serves" },
  serves_max: { out_of_range: "item.error.serves", serves_order: "item.error.serves_order" },
  calories_kcal: { out_of_range: "item.error.calories" },
  highlight: { highlight_invalid: "item.error.highlight" },
  pairs_with: {
    too_many: "item.error.pairs_too_many",
    duplicate: "item.error.pairs_twice",
    item_unknown: "item.error.pairs_unknown",
  },
};

export function isDetailField(field: string): boolean {
  return Object.hasOwn(DETAIL_ERRORS, field);
}

export function detailError(field: string, code: string): MessageKey {
  return DETAIL_ERRORS[field]?.[code] ?? "item.error.invalid";
}

const SPICE = [1, 2, 3, 4, 5] as const;
const MARKS = ["bestseller", "top_pick"] as const;
const MAX_PAIRS = 3;

function Choice({
  label,
  value,
  onChange,
  error,
  children,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  error: string | null;
  children: React.ReactNode;
}) {
  const id = useId();
  const errorId = `${id}-error`;
  return (
    <div className="auth-field">
      <label htmlFor={id}>{label}</label>
      <select
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
      >
        {children}
      </select>
      {error ? (
        <p id={errorId} className="auth-error auth-field-error">
          {error}
        </p>
      ) : null}
    </div>
  );
}

export function DetailsFields({
  value,
  onChange,
  errors,
  menu,
  itemId,
  open,
  onOpen,
}: {
  value: DetailsValues;
  onChange: (patch: Partial<DetailsValues>) => void;
  errors: Record<string, MessageKey>;
  menu: Menu;
  itemId: string | undefined;
  open: boolean;
  onOpen: (open: boolean) => void;
}) {
  const t = useT();
  const err = (field: string) => (errors[field] ? t(errors[field]) : null);
  const number = (label: string, key: keyof Omit<DetailsValues, "pairs">, field: string) => (
    <Field
      label={label}
      value={value[key]}
      onChange={(next) => onChange({ [key]: next })}
      inputMode="numeric"
      autoComplete="off"
      maxLength={5}
      error={err(field)}
      {...(field === "calories_kcal" ? { hint: t("item.calories_hint") } : {})}
    />
  );
  const dishes = menu.categories
    .flatMap((category) => category.items)
    .flatMap((dish) => (dish.name && dish.id !== itemId ? [{ id: dish.id, name: dish.name }] : []));
  const chosen = value.pairs.flatMap((id) => dishes.filter((dish) => dish.id === id));
  const others = dishes.filter((dish) => !value.pairs.includes(dish.id));
  return (
    <details className="menu-details" open={open} onToggle={(e) => onOpen(e.currentTarget.open)}>
      <summary>{t("item.details")}</summary>
      {number(t("item.cook_minutes"), "cook", "cook_minutes")}
      <Choice
        label={t("item.spice")}
        value={value.spice}
        onChange={(spice) => onChange({ spice })}
        error={err("spice_level")}
      >
        <option value="">{t("item.not_set")}</option>
        {SPICE.map((level) => (
          <option key={level} value={String(level)}>
            {t(`item.spice.${level}`)}
          </option>
        ))}
      </Choice>
      {number(t("item.serves_min"), "servesMin", "serves_min")}
      {number(t("item.serves_max"), "servesMax", "serves_max")}
      {number(t("item.calories"), "calories", "calories_kcal")}
      <Choice
        label={t("item.mark")}
        value={value.highlight}
        onChange={(highlight) => onChange({ highlight })}
        error={err("highlight")}
      >
        <option value="">{t("item.not_set")}</option>
        {MARKS.map((mark) => (
          <option key={mark} value={mark}>
            {t(`item.mark.${mark}`)}
          </option>
        ))}
      </Choice>
      <fieldset className="menu-pairs">
        <legend>{t("item.pairs")}</legend>
        {chosen.length > 0 ? (
          <ul>
            {chosen.map((dish) => (
              <li key={dish.id}>
                <span>{dish.name}</span>
                <button
                  type="button"
                  className="auth-link-button"
                  onClick={() => onChange({ pairs: value.pairs.filter((id) => id !== dish.id) })}
                >
                  {t("item.pairs_remove", { name: dish.name })}
                </button>
              </li>
            ))}
          </ul>
        ) : null}
        {chosen.length < MAX_PAIRS && others.length > 0 ? (
          <Choice
            label={t("item.pairs_add")}
            value=""
            onChange={(id) => onChange({ pairs: [...value.pairs, id] })}
            error={null}
          >
            <option value="">{t("item.pairs_choose")}</option>
            {others.map((dish) => (
              <option key={dish.id} value={dish.id}>
                {dish.name}
              </option>
            ))}
          </Choice>
        ) : null}
        {err("pairs_with") ? (
          <p role="alert" className="auth-error auth-field-error">
            {err("pairs_with")}
          </p>
        ) : null}
      </fieldset>
    </details>
  );
}
