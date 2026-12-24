import type { vocabulary as english } from "../en/vocabulary";

export const vocabulary: Record<keyof typeof english, string> = {
  "vocabulary.title": "सार्वजनिक शब्द",
  "vocabulary.intro":
    "भोजन के प्रकार, एलर्जी के तत्व और दाम के लेबल, जैसे सार्वजनिक मेनू में दिखेंगे। कोई शब्द आपकी मंज़ूरी के बाद ही इस्तेमाल होता है; तब तक मेनू अंग्रेज़ी दिखाता है।",
  "vocabulary.language": "भाषा",
  "vocabulary.load_failed": "शब्द लोड नहीं हो सके।",
  "vocabulary.empty": "अभी कोई शब्द नहीं है।",
  "vocabulary.not_approved": "मंज़ूर नहीं",
  "vocabulary.approve": "मंज़ूर करें",
  "vocabulary.approve_one": "मंज़ूर करें: {term}",
  "vocabulary.approve_all": "सब मंज़ूर करें ({n})",
  "vocabulary.approved": "मंज़ूर हो गया।",
  "vocabulary.changed": "आपके पढ़ने के बाद एक शब्द बदल गया। सूची अब नवीनतम है; आपका लिखा हुआ रखा गया है।",
  "vocabulary.saved_now": "अभी सहेजा गया: {label}",
  "vocabulary.error.label_required": "शब्द डालें।",
  "vocabulary.error.text_too_long": "ज़्यादा से ज़्यादा 60 अक्षर रखें।",
  "vocabulary.kind.dietary": "भोजन का प्रकार",
  "vocabulary.kind.dietary_attribute": "आहार संबंधी गुण",
  "vocabulary.kind.allergen": "एलर्जी के तत्व",
  "vocabulary.kind.price_label": "दाम के लेबल",
  "vocabulary.kind.taste_tag": "स्वाद के टैग",
  "vocabulary.kind.featured_type": "ख़ास प्रकार",
  "vocabulary.kind.cooking_request": "पकाने के अनुरोध",
};
