import { useEffect, useRef } from "react";
import { DietMark } from "./DietMark";
import { Facts } from "./Facts";
import { Left } from "./icons";
import { Picture, WIDE } from "./Picture";
import { Placeholder } from "./Placeholder";
import { Price } from "./Price";
import { SoldOut } from "./dish";
import { Spice } from "./Spice";
import { t } from "../strings";
import { pairsOf, say } from "../view";
import type { DishView, Locale, MenuView, Slots } from "../types";

// The page of one dish. Escape or "Back to menu" closes it. Each design styles it and frames
// the picture its own way.
export function DishPage({
  view,
  dish,
  locale,
  slots,
  onClose,
  onOpen,
  kindFirst = false,
  children,
}: {
  view: MenuView;
  dish: DishView;
  locale: Locale;
  slots: Slots | undefined;
  onClose: () => void;
  onOpen: (id: string, from: HTMLElement) => void;
  // The category and marks above the name instead of below it.
  kindFirst?: boolean;
  // Drawn over the picture, inside its frame.
  children?: React.ReactNode;
}) {
  const heading = useRef<HTMLHeadingElement>(null);
  const page = useRef<HTMLDivElement>(null);
  useEffect(() => {
    // The page starts at its top, wherever in the list the dish was; the focus must not move it.
    page.current?.scrollIntoView?.();
    heading.current?.focus({ preventScroll: true });
  }, [dish.id]);

  const name = say(dish.name, locale);
  const description = dish.description && say(dish.description, locale);
  const portion = dish.portion && say(dish.portion, locale);
  const category = view.categories.find((c) => c.dishes.some((d) => d.id === dish.id));
  const kind = category && say(category.name, locale);
  const pairs = pairsOf(view, dish);
  const { state, codes } = dish.allergens;
  const listed = codes.map((code) => say(view.words.allergens[code] ?? { en: code }, locale).text);
  const also = [dish.jain ? "jain" : null, dish.vegan ? "vegan" : null].flatMap((code) => {
    const word = code ? view.words.diet[code] : undefined;
    return word ? [say(word, locale)] : [];
  });
  const word = dish.diet && view.words.diet[dish.diet];
  const diet = word ? say(word, locale) : { text: t(locale, "dietUnknown"), lang: locale };
  const marks = (
    <p className="mr-kind">
      <span lang={diet.lang}>{diet.text}</span>
      {kind ? <span lang={kind.lang}>{kind.text}</span> : null}
      {dish.highlight ? (
        <span>{t(locale, dish.highlight === "bestseller" ? "bestseller" : "topPick")}</span>
      ) : null}
      {also.map((word) => (
        <span key={word.text} lang={word.lang}>
          {word.text}
        </span>
      ))}
      <SoldOut dish={dish} locale={locale} />
    </p>
  );
  return (
    <div ref={page} className="mr-detail" onKeyDown={(e) => e.key === "Escape" && onClose()}>
      <div className="mr-arch mr-detail-arch">
        {dish.photo ? (
          <Picture picture={dish.photo} alt={name.text} eager sizes={WIDE} />
        ) : (
          <Placeholder />
        )}
        <button type="button" className="mr-back" onClick={onClose}>
          <Left />
          <span className="mr-sr">{t(locale, "back")}</span>
        </button>
        {children}
      </div>
      <div className="mr-detail-body">
        {kindFirst ? marks : null}
        <div className="mr-detail-title">
          <DietMark diet={dish.diet} words={view.words} locale={locale} silent />
          <h1 ref={heading} tabIndex={-1} lang={name.lang}>
            {name.text}
          </h1>
        </div>
        {kindFirst ? null : marks}
        {description ? <p lang={description.lang}>{description.text}</p> : null}
        <Facts dish={dish} locale={locale} />
        {dish.spice ? (
          <p className="mr-spice-box">
            <Spice level={dish.spice} locale={locale} />
            <span aria-hidden="true">{t(locale, `spice${dish.spice}`)}</span>
          </p>
        ) : null}
        <ul className="mr-detail-prices">
          {dish.prices.length === 0 ? <li>{t(locale, "onRequest")}</li> : null}
          {dish.prices.map((price) => (
            <li key={price.id}>
              <Price price={price} locale={locale} />
            </li>
          ))}
        </ul>
        {slots?.dish?.(dish)}
        {dish.ingredients.length > 0 ? (
          <Group title={t(locale, "ingredients")}>
            <p>{dish.ingredients.map((word) => say(word, locale).text).join(", ")}</p>
          </Group>
        ) : null}
        <Group title={t(locale, "allergens")}>
          <p>
            {state === "contains"
              ? t(locale, "allergensContains", { list: listed.join(", ") })
              : t(locale, state === "none_confirmed" ? "allergensNone" : "allergensUnknown")}
          </p>
        </Group>
        {portion ? (
          <Group title={t(locale, "portion")}>
            <p lang={portion.lang}>{portion.text}</p>
          </Group>
        ) : null}
        {pairs.length > 0 ? (
          <Group title={t(locale, "pairsWith")}>
            <ul className="mr-pairs">
              {pairs.map((pair) => {
                const other = say(pair.name, locale);
                return (
                  <li key={pair.id}>
                    <button type="button" onClick={(e) => onOpen(pair.id, e.currentTarget)}>
                      <span className="mr-thumb">
                        {pair.photo ? (
                          <Picture picture={pair.photo} alt="" sizes="132px" />
                        ) : (
                          <Placeholder />
                        )}
                      </span>
                      <span lang={other.lang}>{other.text}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </Group>
        ) : null}
        {slots?.detail?.(dish)}
      </div>
    </div>
  );
}

// A part of the dish page under its own small heading.
function Group({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="mr-group">
      <p className="mr-group-title">{title}</p>
      {children}
    </div>
  );
}
