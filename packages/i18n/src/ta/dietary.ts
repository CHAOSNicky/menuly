import type { dietary as english } from "../en/dietary";

export const dietary: Record<keyof typeof english, string> = {
  "dietary.veg": "சைவம்",
  "dietary.non_veg": "அசைவம்",
  "dietary.egg": "முட்டை உள்ளது",
  "dietary.tick": "உணவு வகை மற்றும் ஒவ்வாமை விவரங்களைச் சரிபார்த்தேன், அவை சரி",
  "dietary.unconfirmed":
    "இந்த உணவு வகை மற்றும் ஒவ்வாமை விவரங்களை Menuly உள்ளிட்டது. உறுதி செய்யும் வரை வாடிக்கையாளர்களுக்கு “வழங்கப்படவில்லை” என்று தெரியும்.",
  "dietary.title": "உறுதி செய்ய வேண்டிய உணவு, ஒவ்வாமை விவரங்கள்",
  "dietary.none": "உறுதி செய்ய எதுவும் இல்லை.",
  "dietary.load_failed": "விவரங்களை ஏற்ற முடியவில்லை.",
  "dietary.select": "தேர்ந்தெடு: {name}",
  "dietary.confirm_one": "இவை சரி: {name}",
  "dietary.confirm_selected": "தேர்ந்தவற்றை உறுதிசெய்",
  "dietary.confirm_all": "அனைத்தையும் உறுதிசெய்",
  "dietary.confirmed": "உறுதி செய்யப்பட்டது.",
  "dietary.changed": "இடையில் ஏதோ மாறியது. சமீபத்தியது காட்டப்படுகிறது; மீண்டும் சரிபார்க்கவும்.",
  "dietary.by": "யார் உறுதி செய்தார்",
  "dietary.how": "எப்படி",
  "dietary.how.phone": "தொலைபேசி",
  "dietary.how.whatsapp": "வாட்ஸ்அப்",
  "dietary.when": "உறுதி செய்த நேரம் (இந்திய நேரம்)",
  "dietary.record_missing": "யார், எப்போது என்று தேர்ந்தெடுக்கவும்.",
  "dietary.waiting_count": "உறுதி செய்ய வேண்டிய உணவு விவரங்கள்: {n}",
  "dietary.approval_waiting": "மெனு உங்கள் ஒப்புதலுக்காகக் காத்திருக்கிறது",
};
