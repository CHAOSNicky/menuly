import { say } from "../view";
import { t } from "../strings";
import type { Locale, PriceView } from "../types";

const rupees = (paise: number) =>
  `₹${new Intl.NumberFormat("en-IN", { minimumFractionDigits: paise % 100 === 0 ? 0 : 2 }).format(paise / 100)}`;

// One price of a dish, with its label and, while an offer is valid, both amounts.
export function Price({ price, locale }: { price: PriceView; locale: Locale }) {
  const label = price.label ? say(price.label, locale) : null;
  const usual = rupees(price.paise);
  return (
    <span className="mr-price">
      {label ? (
        <span className="mr-price-label" lang={label.lang}>
          {label.text}
        </span>
      ) : null}
      {price.offerPaise === undefined ? (
        <span className="mr-amount">{usual}</span>
      ) : (
        <>
          <span className="mr-sr" lang={locale}>
            {t(locale, "offerPrice", { offer: rupees(price.offerPaise), usual })}
          </span>
          <span aria-hidden="true">
            <span className="mr-amount">{rupees(price.offerPaise)}</span>
            <s className="mr-usual">{usual}</s>
          </span>
        </>
      )}
    </span>
  );
}
