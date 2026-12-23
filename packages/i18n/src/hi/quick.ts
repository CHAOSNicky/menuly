import type { quick as english } from "../en/quick";

export const quick: Record<keyof typeof english, string> = {
  "quick.title": "उपलब्धता और दाम",
  "quick.empty": "अभी कोई व्यंजन नहीं है।",
  "quick.available": "उपलब्ध",
  "quick.available_for": "उपलब्ध: {name}",
  "quick.edit_prices": "दाम बदलें",
  "quick.edit_prices_for": "दाम बदलें: {name}",
  "quick.close_prices": "बंद करें",
  "quick.close_prices_for": "बंद करें: {name}",
  "quick.rule": "उपलब्ध न होने पर",
  "quick.rule_for": "उपलब्ध न होने पर: {name}",
  "quick.rule.default": "रेस्तराँ का डिफ़ॉल्ट ({value})",
  "quick.saved": "सहेज लिया गया।",
  "quick.error.version_conflict": "किसी और ने यह व्यंजन बदला। नवीनतम मान दिखाए गए हैं; फिर कोशिश करें।",
  "quick.error.forbidden": "आपको यह बदलने की अनुमति नहीं है।",
};
