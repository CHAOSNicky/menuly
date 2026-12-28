import { useId, useRef } from "react";
import { DietMark } from "../parts/DietMark";
import { Facts } from "../parts/Facts";
import { Flame, Left, Right, Star } from "../parts/icons";
import { LanguagePicker } from "../parts/LanguagePicker";
import { Picture } from "../parts/Picture";
import { Placeholder } from "../parts/Placeholder";
import { Price } from "../parts/Price";
import { Search } from "../parts/Search";
import { Slides } from "../parts/Slides";
import { t } from "../strings";
import { useMenu } from "../useMenu";
import { useOpenDish } from "../useOpenDish";
import { onOffer, say } from "../view";
import type { DishView, Locale, MenuProps, MenuView, Slots } from "../types";
import { Detail } from "./Detail";
import "./ember.css";
import "./fonts";

type Open = (id: string, from: HTMLElement) => void;

// The first design: dark, with arched pictures and glowing embers.
export default function Ember({ view, locale, onLocale, slots }: MenuProps) {
  const menu = useMenu(view, locale);
  const open = useOpenDish(view);
  const card = { view, locale, slots, onOpen: open.show };
  const name = say(view.name, locale);
  const words = name.text.split(" ");
  const slogan = view.slogan && say(view.slogan, locale);
  const photoOf = (dishes: DishView[]) => dishes.find((d) => d.photo)?.photo;
  const categoryOf = (dish: DishView) =>
    view.categories.find((c) => c.dishes.some((d) => d.id === dish.id))?.name;
  const choices = [
    { id: undefined, name: { en: "" }, dishes: view.categories.flatMap((c) => c.dishes) },
    ...view.categories,
  ];
  const listTitle = useId();

  return (
    <div className="mr-ember" data-effects={view.effects || undefined}>
      {open.dish ? (
        <Detail
          view={view}
          dish={open.dish}
          locale={locale}
          slots={slots}
          onClose={open.close}
          onOpen={open.show}
        />
      ) : null}
      <div hidden={open.dish !== undefined}>
        <div className="mr-pendants" aria-hidden="true">
          <i />
          <i />
        </div>
        <header className="mr-head">
          {view.logo ? (
            <span className="mr-logo">
              <Picture picture={view.logo} alt="" eager />
            </span>
          ) : (
            <span className="mr-badge">
              <Flame />
            </span>
          )}
          <div className="mr-brand">
            <h1 lang={name.lang}>
              {words.length > 1 ? (
                <>
                  {words.slice(0, -1).join(" ")} <span>{words.at(-1)}</span>
                </>
              ) : (
                name.text
              )}
            </h1>
            {slogan ? <p lang={slogan.lang}>{slogan.text}</p> : null}
          </div>
          {slots?.header}
        </header>
        <LanguagePicker languages={view.languages} locale={locale} onLocale={onLocale} />
        <ul className="mr-meta">
          {view.place ? <li>{view.place}</li> : null}
          <li>{t(locale, "categoryCount", { n: String(view.categories.length) })}</li>
          {view.google ? (
            <li className="mr-google">
              <Star />{" "}
              {t(locale, "google", {
                rating: view.google.rating,
                count: String(view.google.reviews),
              })}
            </li>
          ) : null}
        </ul>

        {menu.slides.length > 0 ? (
          <Slides
            label={t(locale, "highlights")}
            effects={view.effects}
            locale={locale}
            slides={menu.slides.map((dish, i) => ({
              id: dish.id,
              content: <Hero {...card} dish={dish} kind={categoryOf(dish)} eager={i === 0} />,
            }))}
          />
        ) : view.cover ? (
          <div className="mr-arch mr-cover">
            <Picture picture={view.cover} alt="" eager />
          </div>
        ) : null}

        <section className="mr-categories">
          <h2>{t(locale, "categories")}</h2>
          <div className="mr-category-row">
            {choices.map((c) => {
              const label = c.id === undefined ? null : say(c.name, locale);
              const photo = photoOf(c.dishes);
              return (
                <button
                  key={c.id ?? "all"}
                  type="button"
                  className="mr-category"
                  aria-pressed={menu.category === c.id}
                  onClick={() => menu.setCategory(c.id)}
                >
                  <span className="mr-thumb">
                    {photo ? <Picture picture={photo} alt="" /> : <Placeholder />}
                  </span>
                  <span className="mr-category-name" lang={label?.lang}>
                    {label ? label.text : t(locale, "all")}
                  </span>
                  <span className="mr-category-count">
                    {t(locale, "dishCount", { n: String(c.dishes.length) })}
                  </span>
                </button>
              );
            })}
          </div>
        </section>

        <Rail {...card} title={t(locale, "bestSellers")} dishes={menu.bestSellers} />
        <Rail {...card} title={t(locale, "topPicks")} dishes={menu.topPicks} />

        {menu.offers.length > 0 ? (
          <section className="mr-offers">
            <h2>{t(locale, "offers")}</h2>
            <ul className="mr-rail">
              {menu.offers.map((dish) => (
                <Ticket key={dish.id} {...card} dish={dish} kind={categoryOf(dish)} />
              ))}
            </ul>
          </section>
        ) : null}

        <Search
          query={menu.query}
          onQuery={menu.setQuery}
          vegOnly={menu.vegOnly}
          onVegOnly={menu.setVegOnly}
          locale={locale}
        />

        <section className="mr-dishes" aria-labelledby={listTitle}>
          <h2 id={listTitle}>{t(locale, "menu")}</h2>
          {menu.listed.length === 0 ? <p className="mr-empty">{t(locale, "noMatch")}</p> : null}
          {menu.listed.map((c) => {
            const label = say(c.name, locale);
            return (
              <div key={c.id}>
                <h3 lang={label.lang}>{label.text}</h3>
                <ul className="mr-list">
                  {c.dishes.map((dish) => (
                    <Card key={dish.id} {...card} dish={dish} />
                  ))}
                </ul>
              </div>
            );
          })}
        </section>

        <footer className="mr-foot">
          {view.taxDisplay === "not_specified" ? null : (
            <p>{t(locale, view.taxDisplay === "inclusive" ? "taxInclusive" : "taxExclusive")}</p>
          )}
          <p>{t(locale, "allergenNote")}</p>
          {slots?.footer}
          <p className="mr-powered">{t(locale, "poweredBy")}</p>
        </footer>
        {slots?.bar}
      </div>
    </div>
  );
}

type CardProps = {
  view: MenuView;
  locale: Locale;
  slots: Slots | undefined;
  onOpen: Open;
  dish: DishView;
};

// A dish's name as the way to its page; the whole card is its target.
function Name({ dish, locale, onOpen }: Pick<CardProps, "dish" | "locale" | "onOpen">) {
  const name = say(dish.name, locale);
  return (
    <button
      type="button"
      className="mr-open"
      lang={name.lang}
      onClick={(e) => onOpen(dish.id, e.currentTarget)}
    >
      {name.text}
    </button>
  );
}

// The first price of a dish, or that it is asked for.
function From({ dish, locale }: Pick<CardProps, "dish" | "locale">) {
  const price = dish.prices[0];
  return price ? (
    <Price price={price} locale={locale} />
  ) : (
    <span className="mr-on-request">{t(locale, "onRequest")}</span>
  );
}

function Mark({ dish, locale }: { dish: DishView; locale: Locale }) {
  const key =
    dish.highlight === "bestseller" ? "bestseller" : dish.highlight ? "topPick" : undefined;
  return key ? <span className="mr-ribbon">{t(locale, key)}</span> : null;
}

function Card({ view, locale, slots, onOpen, dish }: CardProps) {
  const description = dish.description && say(dish.description, locale);
  return (
    <li className="mr-card">
      <div className="mr-thumb">
        {dish.photo ? <Picture picture={dish.photo} alt="" /> : <Placeholder />}
        <Mark dish={dish} locale={locale} />
      </div>
      <div className="mr-info">
        <h4>
          <DietMark diet={dish.diet} words={view.words} locale={locale} />{" "}
          <Name dish={dish} locale={locale} onOpen={onOpen} />
        </h4>
        {description ? (
          <p className="mr-description" lang={description.lang}>
            {description.text}
          </p>
        ) : null}
        <Facts dish={dish} locale={locale} />
        <div className="mr-card-foot">
          <From dish={dish} locale={locale} />
          {dish.available ? null : <span className="mr-sold-out">{t(locale, "soldOut")}</span>}
          {slots?.dish?.(dish)}
        </div>
      </div>
    </li>
  );
}

function Hero({
  locale,
  slots,
  onOpen,
  dish,
  kind,
  eager,
}: CardProps & { kind: DishView["name"] | undefined; eager: boolean }) {
  const script = kind && say(kind, locale);
  const description = dish.description && say(dish.description, locale);
  const tag = t(
    locale,
    onOffer(dish) ? "offer" : dish.highlight === "top_pick" ? "topPick" : "bestseller",
  );
  return (
    <>
      <span className="mr-hero-word" lang={locale} aria-hidden="true">
        {tag}
      </span>
      <article className="mr-arch mr-hero">
        {dish.photo ? <Picture picture={dish.photo} alt="" eager={eager} /> : null}
        <span className="mr-shade" />
        <span className="mr-embers" aria-hidden="true">
          {Array.from({ length: 12 }, (_, i) => (
            <i key={i} />
          ))}
        </span>
        <span className="mr-tag">{tag}</span>
        <div className="mr-hero-copy">
          {script ? (
            <p className="mr-script" lang={script.lang}>
              {script.text}
            </p>
          ) : null}
          <p className="mr-hero-name">
            <Name dish={dish} locale={locale} onOpen={onOpen} />
          </p>
          {description ? (
            <p className="mr-description" lang={description.lang}>
              {description.text}
            </p>
          ) : null}
          <div className="mr-card-foot">
            <From dish={dish} locale={locale} />
            {slots?.dish?.(dish)}
          </div>
        </div>
      </article>
    </>
  );
}

// A row of cards that slides sideways, with arrows.
function Rail({
  title,
  dishes,
  view,
  locale,
  slots,
  onOpen,
}: Omit<CardProps, "dish"> & { title: string; dishes: DishView[] }) {
  const row = useRef<HTMLUListElement>(null);
  const id = useId();
  if (dishes.length === 0) return null;
  const slide = (way: 1 | -1) =>
    row.current?.scrollBy?.({ left: way * row.current.clientWidth * 0.7 });
  return (
    <section className="mr-rail-section" aria-labelledby={id}>
      <div className="mr-rail-head">
        <h2 id={id}>{title}</h2>
        {dishes.length > 1 ? (
          <span className="mr-arrows">
            <button type="button" onClick={() => slide(-1)}>
              <Left />
              <span className="mr-sr">{t(locale, "previous")}</span>
            </button>
            <button type="button" onClick={() => slide(1)}>
              <Right />
              <span className="mr-sr">{t(locale, "next")}</span>
            </button>
          </span>
        ) : null}
      </div>
      <ul className="mr-rail" ref={row}>
        {dishes.map((dish) => (
          <li key={dish.id} className="mr-rail-card">
            <div className="mr-thumb">
              {dish.photo ? <Picture picture={dish.photo} alt="" /> : <Placeholder />}
              <Mark dish={dish} locale={locale} />
            </div>
            <h3>
              <DietMark diet={dish.diet} words={view.words} locale={locale} />{" "}
              <Name dish={dish} locale={locale} onOpen={onOpen} />
            </h3>
            <Facts dish={dish} locale={locale} />
            <div className="mr-card-foot">
              <From dish={dish} locale={locale} />
              {slots?.dish?.(dish)}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Ticket({
  locale,
  slots,
  onOpen,
  dish,
  kind,
}: CardProps & { kind: DishView["name"] | undefined }) {
  const price = dish.prices.find((p) => p.offerPaise !== undefined);
  const off = price?.offerPaise !== undefined ? 1 - price.offerPaise / price.paise : 0;
  const sub = kind && say(kind, locale);
  return (
    <li className="mr-ticket">
      <div className="mr-thumb">
        {dish.photo ? <Picture picture={dish.photo} alt="" /> : <Placeholder />}
      </div>
      <div className="mr-info">
        <h3>
          <Name dish={dish} locale={locale} onOpen={onOpen} />
        </h3>
        {sub ? <p lang={sub.lang}>{sub.text}</p> : null}
      </div>
      <div className="mr-card-foot">
        {price ? <Price price={price} locale={locale} /> : null}
        <span className="mr-off">−{Math.round(off * 100)}%</span>
        {slots?.dish?.(dish)}
      </div>
    </li>
  );
}
