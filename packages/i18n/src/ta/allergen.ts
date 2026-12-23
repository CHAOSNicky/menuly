import type { allergen as english } from "../en/allergen";

export const allergen: Record<keyof typeof english, string> = {
  "allergen.title": "ஒவ்வாமைப் பொருட்கள்",
  "allergen.state.contains": "கொண்டுள்ளது",
  "allergen.state.none_confirmed": "எதுவும் இல்லை, உணவகம் உறுதிசெய்தது",
  "allergen.state.not_provided": "ஒவ்வாமைத் தகவல் வழங்கப்படவில்லை",
  "allergen.codes": "உள்ள ஒவ்வாமைப் பொருட்கள்",
  "allergen.gluten_cereals": "குளூட்டன் உள்ள தானியங்கள்",
  "allergen.crustaceans": "நண்டு, இறால் வகைகள்",
  "allergen.milk": "பால்",
  "allergen.eggs": "முட்டை",
  "allergen.fish": "மீன்",
  "allergen.peanuts": "நிலக்கடலை",
  "allergen.tree_nuts": "மரக் கொட்டைகள்",
  "allergen.soybeans": "சோயாபீன்",
  "allergen.sulphites": "சல்பைட்",
};
