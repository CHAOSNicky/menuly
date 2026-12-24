import type { vocabulary as english } from "../en/vocabulary";

export const vocabulary: Record<keyof typeof english, string> = {
  "vocabulary.title": "பொதுச் சொற்கள்",
  "vocabulary.intro":
    "உணவு வகைகள், ஒவ்வாமைப் பொருட்கள், விலைக் குறிச்சொற்கள் பொது மெனுவில் தோன்றும் விதம். நீங்கள் ஒப்புக்கொண்ட பின்னரே ஒரு சொல் பயன்படும்; அதுவரை மெனு ஆங்கிலத்தைக் காட்டும்.",
  "vocabulary.language": "மொழி",
  "vocabulary.load_failed": "சொற்களை ஏற்ற முடியவில்லை.",
  "vocabulary.empty": "இன்னும் சொற்கள் இல்லை.",
  "vocabulary.not_approved": "ஒப்புக்கொள்ளப்படவில்லை",
  "vocabulary.approve": "ஒப்புக்கொள்",
  "vocabulary.approve_one": "ஒப்புக்கொள்: {term}",
  "vocabulary.approve_all": "அனைத்தையும் ஒப்புக்கொள் ({n})",
  "vocabulary.approved": "ஒப்புக்கொள்ளப்பட்டது.",
  "vocabulary.changed":
    "நீங்கள் படித்த பிறகு ஒரு சொல் மாறியது. பட்டியல் இப்போது புதியது; நீங்கள் தட்டச்சு செய்தது வைக்கப்பட்டுள்ளது.",
  "vocabulary.saved_now": "இப்போது சேமிக்கப்பட்டது: {label}",
  "vocabulary.error.label_required": "சொல்லை உள்ளிடவும்.",
  "vocabulary.error.text_too_long": "அதிகபட்சம் 60 எழுத்துகள் பயன்படுத்தவும்.",
  "vocabulary.kind.dietary": "உணவு வகை",
  "vocabulary.kind.dietary_attribute": "உணவுப் பண்புகள்",
  "vocabulary.kind.allergen": "ஒவ்வாமைப் பொருட்கள்",
  "vocabulary.kind.price_label": "விலைக் குறிச்சொற்கள்",
  "vocabulary.kind.taste_tag": "சுவைக் குறிச்சொற்கள்",
  "vocabulary.kind.featured_type": "சிறப்பு வகைகள்",
  "vocabulary.kind.cooking_request": "சமையல் கோரிக்கைகள்",
};
