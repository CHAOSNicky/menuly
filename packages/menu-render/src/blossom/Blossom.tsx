import { useId } from "react";
import { categoryOf, From, Name, Ribbon, SoldOut } from "../parts/dish";
import type { CardProps } from "../parts/dish";
import { DietMark } from "../parts/DietMark";
import { DishPage } from "../parts/DishPage";
import { Facts } from "../parts/Facts";
import { Star } from "../parts/icons";
import { LanguagePicker } from "../parts/LanguagePicker";
import { Picture, WIDE } from "../parts/Picture";
import { Placeholder } from "../parts/Placeholder";
import { Powered } from "../parts/Powered";
import { Search } from "../parts/Search";
import { Slides } from "../parts/Slides";
import { t } from "../strings";
import { useMenu } from "../useMenu";
import { useOpenDish } from "../useOpenDish";
import { onOffer, say } from "../view";
import type { MenuProps } from "../types";
import { Branch, Sprig } from "./Branch";
import { HouseLines } from "./House";
import "./blossom.css";
import "./fonts";

// The second design: ivory, with a blossom branch and the slides in a glass house.
export default function Blossom({ view, locale, onLocale, slots, phoneBack, siteUrl }: MenuProps) {
  const menu = useMenu(view, locale);
  const open = useOpenDish(view, phoneBack);
  const card = { view, locale, slots, onOpen: open.show };
  const name = say(view.name, locale);
  const words = name.text.split(" ");
  const slogan = view.slogan && say(view.slogan, locale);
  const listTitle = useId();
  const offersTitle = useId();
  const choices = [{ id: undefined, name: { en: "" }, dishes: [] }, ...view.categories];

  return (
    <div className="mr-blossom" data-effects={view.effects || undefined}>
      <span className="mr-leaves" aria-hidden="true" />
      {view.effects ? (
        <div className="mr-petals" aria-hidden="true">
          {Array.from({ length: 7 }, (_, i) => (
            <i key={i} />
          ))}
        </div>
      ) : null}
      {open.dish ? (
        <DishPage
          view={view}
          dish={open.dish}
          locale={locale}
          slots={slots}
          onClose={open.close}
          onOpen={open.show}
          kindFirst
        >
          <HouseLines />
          <p className="mr-slab" lang={name.lang}>
            {name.text}
          </p>
        </DishPage>
      ) : null}
      <div hidden={open.dish !== undefined}>
        <div className="mr-topbar">
          {view.logo ? (
            <span className="mr-logo">
              <Picture picture={view.logo} alt="" eager sizes="48px" />
            </span>
          ) : (
            <span className="mr-wordmark" lang={name.lang} aria-hidden="true">
              <Sprig />
              {words[0]}
            </span>
          )}
          {slots?.header}
        </div>
        <LanguagePicker languages={view.languages} locale={locale} onLocale={onLocale} />
        <header className="mr-head">
          <Branch className="mr-branch" />
          {slogan ? (
            <p className="mr-script" lang={slogan.lang}>
              {slogan.text}
            </p>
          ) : null}
          <h1 lang={name.lang}>
            {words.length > 1 ? (
              <>
                {words.slice(0, -1).join(" ")} <span>{words.at(-1)}</span>
              </>
            ) : (
              name.text
            )}
          </h1>
          <ul className="mr-meta">
            {view.google ? (
              <li className="mr-google">
                <Star />{" "}
                {t(locale, "google", {
                  rating: view.google.rating,
                  count: String(view.google.reviews),
                })}
              </li>
            ) : null}
            {view.place ? <li>{view.place}</li> : null}
          </ul>
        </header>

        {menu.slides.length > 0 ? (
          <Slides
            label={t(locale, "highlights")}
            effects={view.effects}
            locale={locale}
            slides={menu.slides.map((dish, i) => ({
              id: dish.id,
              content: <House {...card} dish={dish} eager={i === 0} />,
            }))}
          />
        ) : view.cover ? (
          <div className="mr-house mr-cover">
            <div className="mr-arch">
              <Picture picture={view.cover} alt="" eager sizes={WIDE} />
              <HouseLines />
            </div>
            <p className="mr-slab" lang={name.lang}>
              {name.text}
            </p>
          </div>
        ) : null}

        {menu.offers.length > 0 ? (
          <section className="mr-offers" aria-labelledby={offersTitle}>
            <h2 id={offersTitle}>{t(locale, "offers")}</h2>
            <ul className="mr-rail">
              {menu.offers.map((dish) => (
                <li key={dish.id} className="mr-offer">
                  <div className="mr-thumb">
                    {dish.photo ? (
                      <Picture picture={dish.photo} alt="" sizes="56px" />
                    ) : (
                      <Placeholder />
                    )}
                  </div>
                  <div className="mr-info">
                    <h3>
                      <Name dish={dish} locale={locale} onOpen={open.show} />
                    </h3>
                    <From dish={dish} locale={locale} />
                    <SoldOut dish={dish} locale={locale} />
                    {slots?.dish?.(dish)}
                  </div>
                </li>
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

        <section className="mr-categories">
          <h2>{t(locale, "categories")}</h2>
          <div className="mr-category-row">
            {choices.map((c) => {
              const label = c.id === undefined ? null : say(c.name, locale);
              const photo = c.dishes.find((d) => d.photo)?.photo;
              return (
                <button
                  key={c.id ?? "all"}
                  type="button"
                  className="mr-category"
                  aria-pressed={menu.category === c.id}
                  onClick={() => menu.setCategory(c.id)}
                >
                  {photo ? (
                    <span className="mr-thumb">
                      <Picture picture={photo} alt="" sizes="32px" />
                    </span>
                  ) : null}
                  <span lang={label?.lang}>{label ? label.text : t(locale, "all")}</span>
                </button>
              );
            })}
          </div>
        </section>

        <section className="mr-dishes" aria-labelledby={listTitle}>
          <h2 id={listTitle}>{t(locale, "menu")}</h2>
          {menu.listed.length === 0 ? (
            <p className="mr-empty">
              {t(locale, view.categories.some((c) => c.dishes.length > 0) ? "noMatch" : "noDishes")}
            </p>
          ) : null}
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
          <Branch className="mr-foot-branch" />
          <p className="mr-foot-categories">
            {view.categories.map((c) => say(c.name, locale).text).join(" · ")}
          </p>
          {view.taxDisplay === "not_specified" ? null : (
            <p>{t(locale, view.taxDisplay === "inclusive" ? "taxInclusive" : "taxExclusive")}</p>
          )}
          <p>{t(locale, "allergenNote")}</p>
          <p>{t(locale, "allergenSource")}</p>
          {slots?.footer}
          <Powered locale={locale} siteUrl={siteUrl} />
        </footer>
        {slots?.bar}
      </div>
    </div>
  );
}

// One slide: the dish inside the glass house, with the restaurant's name on its base.
function House({ view, locale, slots, onOpen, dish, eager }: CardProps & { eager: boolean }) {
  const name = say(view.name, locale);
  const description = dish.description && say(dish.description, locale);
  const kind = categoryOf(view, dish);
  const script = kind && say(kind, locale);
  const tag = t(
    locale,
    onOffer(dish) ? "offer" : dish.highlight === "top_pick" ? "topPick" : "bestseller",
  );
  return (
    <article className="mr-house">
      <div className="mr-arch">
        {dish.photo ? <Picture picture={dish.photo} alt="" eager={eager} sizes={WIDE} /> : null}
        <HouseLines />
        <span className="mr-steam" aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
        <span className="mr-tag">{tag}</span>
        <div className="mr-panel">
          <div className="mr-info">
            <p className="mr-hero-name">
              <Name dish={dish} locale={locale} onOpen={onOpen} />
            </p>
            {description ? (
              <p className="mr-description" lang={description.lang}>
                {description.text}
              </p>
            ) : script ? (
              <p className="mr-description" lang={script.lang}>
                {script.text}
              </p>
            ) : null}
          </div>
          <div className="mr-card-foot">
            <From dish={dish} locale={locale} />
            {slots?.dish?.(dish)}
          </div>
        </div>
      </div>
      <p className="mr-slab" lang={name.lang}>
        {name.text}
      </p>
    </article>
  );
}

function Card({ view, locale, slots, onOpen, dish }: CardProps) {
  const description = dish.description && say(dish.description, locale);
  return (
    <li className="mr-card">
      <div className="mr-thumb">
        {dish.photo ? <Picture picture={dish.photo} alt="" sizes="104px" /> : <Placeholder />}
        <Ribbon dish={dish} locale={locale} />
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
          <SoldOut dish={dish} locale={locale} />
          {slots?.dish?.(dish)}
        </div>
      </div>
    </li>
  );
}
