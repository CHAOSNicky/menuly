import type { allergen as english } from "../en/allergen";

export const allergen: Record<keyof typeof english, string> = {
  "allergen.title": "एलर्जी के तत्व",
  "allergen.state.contains": "इसमें है",
  "allergen.state.none_confirmed": "कोई नहीं, रेस्तराँ ने पुष्टि की",
  "allergen.state.not_provided": "एलर्जी की जानकारी नहीं दी गई",
  "allergen.codes": "मौजूद एलर्जी के तत्व",
  "allergen.gluten_cereals": "ग्लूटेन वाले अनाज",
  "allergen.crustaceans": "झींगा-केकड़ा जैसे जीव",
  "allergen.milk": "दूध",
  "allergen.eggs": "अंडे",
  "allergen.fish": "मछली",
  "allergen.peanuts": "मूँगफली",
  "allergen.tree_nuts": "मेवे (पेड़ के)",
  "allergen.soybeans": "सोयाबीन",
  "allergen.sulphites": "सल्फ़ाइट",
};
