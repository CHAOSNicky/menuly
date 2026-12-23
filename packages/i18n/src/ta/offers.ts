import type { offers as english } from "../en/offers";

export const offers: Record<keyof typeof english, string> = {
  "offers.title": "சலுகை விலைகள்",
  "offers.hint": "விருப்பம். சலுகை விலை வழக்கமான விலையுடன் காட்டப்படும்; அதைவிடக் குறைவாக இருக்க வேண்டும்.",
  "offers.entry": "விலை {n}",
  "offers.amount": "சலுகை விலை, ரூபாயில்: {label}",
  "offers.regular": "வழக்கமான விலை: {price}",
  "offers.from": "சலுகை தொடக்கம் (இந்திய நேரம்)",
  "offers.to": "சலுகை முடிவு (இந்திய நேரம்)",
  "offers.error.amount_invalid": "99 அல்லது 99.50 போன்ற, ₹0 ஐ விட அதிகமான தொகையை உள்ளிடவும்.",
  "offers.error.not_below_price": "சலுகை விலை வழக்கமான விலையைவிடக் குறைவாக இருக்க வேண்டும்.",
  "offers.error.entry_unknown":
    "இந்த விலை இனி இல்லை. சமீபத்திய விலைகள் காட்டப்படுகின்றன; மீண்டும் முயற்சிக்கவும்.",
  "offers.error.duplicate": "ஒரு விலைக்கு ஒரு சலுகை மட்டுமே இருக்கலாம்.",
  "offers.error.not_allowed": "விலை கேட்டால் சொல்லப்படும் உணவுக்குச் சலுகை கிடையாது.",
  "offers.error.dates_invalid": "முடிவு தொடக்கத்துக்குப் பிறகு இருக்க வேண்டும்.",
  "offers.error.dates_without_offer": "தேதிகளுக்குக் குறைந்தது ஒரு சலுகை விலை தேவை.",
  "offers.error.date_invalid": "சரியான தேதியையும் நேரத்தையும் உள்ளிடவும்.",
};
