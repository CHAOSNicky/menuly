import type { prices as english } from "../en/prices";

export const prices: Record<keyof typeof english, string> = {
  "prices.title": "விலைகள்",
  "prices.mode": "விலை வகை",
  "prices.mode.listed": "பட்டியலிட்ட விலை",
  "prices.mode.on_request": "விலை கேட்டால் சொல்லப்படும்",
  "prices.on_request_note": "விலை எதுவும் காட்டப்படாது. விருந்தினர்கள் உணவகத்திடம் கேட்பார்கள்.",
  "prices.label": "லேபிள் (விலை {n})",
  "prices.label.none": "லேபிள் இல்லை",
  "prices.label.custom": "தனிப்பயன் லேபிள்",
  "prices.custom": "தனிப்பயன் லேபிள் உரை (விலை {n})",
  "prices.amount": "ரூபாயில் தொகை (விலை {n})",
  "prices.add": "விலையைச் சேர்",
  "prices.remove": "விலையை நீக்கு (விலை {n})",
  "prices.max": "அதிகபட்சம் 6 விலைகளைச் சேர்க்கலாம்.",
  "prices.save": "விலைகளைச் சேமி",
  "prices.saved": "விலைகள் சேமிக்கப்பட்டன.",
  "prices.error.amount_invalid": "120 அல்லது 120.50 போன்ற தொகையை உள்ளிடவும்.",
  "prices.error.amount_zero": "தொகை ₹0 ஐ விட அதிகமாக இருக்க வேண்டும்.",
  "prices.error.amount_too_large": "தொகை ₹10,00,000 ஐ விட அதிகமாக இருக்கக்கூடாது.",
  "prices.error.label_required": "இரண்டு அல்லது அதற்கு மேற்பட்ட விலைகள் இருந்தால் ஒவ்வொன்றுக்கும் லேபிள் தேவை.",
  "prices.error.label_duplicate": "ஒவ்வொரு விலைக்கும் வெவ்வேறு லேபிள் தேவை.",
  "prices.error.label_invalid":
    "நிலையான லேபிளைத் தேர்வு செய்யவும், அல்லது 1 முதல் 30 எழுத்துகள் வரை எழுதவும்.",
  "prices.error.entries_count": "1 முதல் 6 விலைகளை உள்ளிடவும்.",
  "prices.error.version_conflict":
    "வேறொருவர் இந்த விலைகளை மாற்றினார். சமீபத்திய விலைகள் காட்டப்படுகின்றன; மீண்டும் முயற்சிக்கவும்.",
  "prices.error.forbidden": "விலைகளை மாற்ற உங்களுக்கு அனுமதி இல்லை.",
};
