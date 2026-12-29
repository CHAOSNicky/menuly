import type { components } from "@menuly/api-client";
import { useT } from "@menuly/i18n";

type Branding = components["schemas"]["OnboardingBranding"];

// The names of the menu designs are names, the same in every language.
const DESIGNS: Record<string, string> = { ember: "Ember", blossom: "Blossom" };

// The name, words, look and pictures of the restaurant as the approval shows them (D-143).
export function BrandingSection({
  rid,
  branding,
  translations,
  comment,
}: {
  rid: string;
  branding: Branding;
  translations: React.ReactNode;
  comment: React.ReactNode;
}) {
  const t = useT();
  const picture = (id: string) => `/api/restaurants/${rid}/branding/pictures/${id}/image?width=384`;
  const colour = (value: string) => (value === "" ? t("menu_approval.default_colour") : value);
  const name = branding.display_name;
  return (
    <section className="menu-category">
      <h2>{t("menu_approval.branding")}</h2>
      <p>{name}</p>
      {branding.logo ? (
        <img
          className="approval-logo"
          src={picture(branding.logo)}
          alt={t("menu_approval.logo_alt", { name })}
        />
      ) : null}
      {branding.cover ? (
        <img
          className="menu-photo"
          loading="lazy"
          src={picture(branding.cover)}
          alt={t("menu_approval.cover_alt", { name })}
        />
      ) : null}
      {branding.slogan ? <p>{t("menu_approval.slogan", { text: branding.slogan })}</p> : null}
      {branding.description ? <p>{branding.description}</p> : null}
      <p>{t("menu_approval.design", { name: DESIGNS[branding.template] ?? branding.template })}</p>
      <p>{t("menu_approval.main_colour", { colour: colour(branding.main_colour) })}</p>
      <p>{t("menu_approval.accent_colour", { colour: colour(branding.accent_colour) })}</p>
      <p>{t(branding.effects ? "menu_approval.effects_on" : "menu_approval.effects_off")}</p>
      {branding.google_rating ? (
        <p>
          {t("menu_approval.google", {
            rating: branding.google_rating,
            count: String(branding.google_reviews),
          })}
        </p>
      ) : null}
      {translations}
      {comment}
    </section>
  );
}
