import type { restaurant as english } from "../en/restaurant";

export const restaurant: Record<keyof typeof english, string> = {
  "restaurant.nav.home": "முகப்பு",
  "restaurant.picker.title": "உணவகத்தைத் தேர்வு செய்யவும்",
  "restaurant.picker.help":
    "நீங்கள் ஒன்றுக்கு மேற்பட்ட உணவகங்களில் உறுப்பினர். வேலை செய்ய வேண்டியதைத் தேர்வு செய்யவும்.",
  "restaurant.empty.title": "இன்னும் உணவகம் இல்லை",
  "restaurant.empty.body":
    "உங்கள் கணக்கு எந்த உணவகத்திலும் உறுப்பினராக இல்லை. Menuly குழுவிடமோ உங்கள் உணவக உரிமையாளரிடமோ அழைக்கக் கேளுங்கள்.",
  "restaurant.closed_notice": "அந்த உணவகத்துக்கான அணுகல் இனி உங்களுக்கு இல்லை.",
  "restaurant.load_failed": "உணவகத்தை ஏற்ற முடியவில்லை.",
  "restaurant.home.address": "பொது மெனு முகவரி",
  "restaurant.home.status": "நிலை",
  "restaurant.status.onboarding": "அமைக்கப்படுகிறது",
  "restaurant.status.active": "செயலில்",
  "restaurant.status.paused": "இடைநிறுத்தப்பட்டது",
  "restaurant.status.churned": "மூடப்பட்டது",
  "restaurant.read_only":
    "உங்கள் மெனு நிறுத்தப்பட்டுள்ளது, எதையும் மாற்ற முடியாது. மீண்டும் இயக்க Menuly-க்குத் தெரிவிக்கவும்.",
  "restaurant.read_only_orders":
    "உங்கள் மெனு நிறுத்தப்பட்டுள்ளது. திறந்த ஆர்டர்களை முடிக்கலாம், புதியவற்றை எடுக்க முடியாது. மீண்டும் இயக்க Menuly-க்குத் தெரிவிக்கவும்.",
};
