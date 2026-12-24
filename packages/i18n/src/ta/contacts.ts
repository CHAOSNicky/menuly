import type { contacts as english } from "../en/contacts";

export const contacts: Record<keyof typeof english, string> = {
  "contacts.title": "தொடர்பு விவரங்கள்",
  "contacts.phone": "தொலைபேசி",
  "contacts.whatsapp": "வாட்ஸ்அப்",
  "contacts.email": "மின்னஞ்சல்",
  "contacts.address_line1": "முகவரி வரி 1",
  "contacts.address_line2": "முகவரி வரி 2",
  "contacts.locality": "பகுதி",
  "contacts.city": "நகரம்",
  "contacts.pincode": "அஞ்சல் குறியீடு",
  "contacts.maps_url": "வரைபட இணைப்பு",
  "contacts.phone_hint": "பத்து இலக்கங்கள். +91 தானாகச் சேர்க்கப்படும்.",
  "contacts.save": "சேமி",
  "contacts.saved": "தொடர்பு விவரங்கள் சேமிக்கப்பட்டன.",
  "contacts.not_set": "அமைக்கப்படவில்லை",
  "contacts.read_only": "இந்த விவரங்களைப் படிக்கலாம். உரிமையாளரோ மேலாளரோ இவற்றை மாற்றலாம்.",
  "contacts.load_failed": "தொடர்பு விவரங்களை ஏற்ற முடியவில்லை.",
  "contacts.error.phone": "6 முதல் 9 வரையிலான இலக்கத்தில் தொடங்கும் 10 இலக்க இந்திய மொபைல் எண்ணை உள்ளிடவும்.",
  "contacts.error.email": "சரியான மின்னஞ்சல் முகவரியை உள்ளிடவும்.",
  "contacts.error.pincode": "0 இல் தொடங்காத 6 இலக்க அஞ்சல் குறியீட்டை உள்ளிடவும்.",
  "contacts.error.maps_url": "https:// எனத் தொடங்கும் இணைப்பை உள்ளிடவும் (500 எழுத்துகள் வரை).",
  "contacts.error.text": "குறைவான எழுத்துகளைப் பயன்படுத்தவும்; வரி முறிவுகள் வேண்டாம்.",
  "contacts.error.version_conflict":
    "வேறொருவர் இந்த விவரங்களை மாற்றினார். மீண்டும் ஏற்றப்பட்டது; சரிபார்த்து மீண்டும் சேமிக்கவும்.",
  "contacts.error.forbidden": "இந்த விவரங்களை மாற்ற உங்களுக்கு அனுமதி இல்லை.",
};
