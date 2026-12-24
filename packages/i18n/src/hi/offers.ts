import type { offers as english } from "../en/offers";

export const offers: Record<keyof typeof english, string> = {
  "offers.title": "ऑफ़र के दाम",
  "offers.hint": "वैकल्पिक। ऑफ़र का दाम सामान्य दाम के साथ दिखता है और उससे कम होना चाहिए।",
  "offers.entry": "दाम {n}",
  "offers.amount": "ऑफ़र का दाम, रुपये में: {label}",
  "offers.regular": "सामान्य दाम: {price}",
  "offers.from": "ऑफ़र शुरू (भारतीय समय)",
  "offers.to": "ऑफ़र खत्म (भारतीय समय)",
  "offers.error.amount_invalid": "99 या 99.50 जैसी राशि डालें, जो ₹0 से ज़्यादा हो।",
  "offers.error.not_below_price": "ऑफ़र का दाम सामान्य दाम से कम होना चाहिए।",
  "offers.error.entry_unknown": "यह दाम अब मौजूद नहीं है। नवीनतम दाम दिखाए गए हैं; फिर कोशिश करें।",
  "offers.error.duplicate": "एक दाम पर एक ही ऑफ़र हो सकता है।",
  "offers.error.not_allowed": "पूछने पर दाम वाले व्यंजन पर ऑफ़र नहीं होता।",
  "offers.error.dates_invalid": "खत्म होने का समय शुरू होने के बाद का होना चाहिए।",
  "offers.error.dates_without_offer": "तारीख़ों के लिए कम से कम एक ऑफ़र का दाम चाहिए।",
  "offers.error.date_invalid": "सही तारीख़ और समय डालें।",
};
