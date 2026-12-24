import type { change_request as english } from "../en/change_request";

export const change_request: Record<keyof typeof english, string> = {
  "change_request.title": "உணவகத்தின் கோரிக்கை",
  "change_request.locked":
    "மெனுவை மாற்றும் முன் உணவகத்தின் கோரிக்கையைப் பதிவு செய்யவும். ஓர் உணவையோ வகையையோ மறைக்க அது தேவையில்லை.",
  "change_request.waiting":
    "மெனு உணவகத்தின் ஒப்புதலுக்காகக் காத்திருப்பதால் மாற்ற முடியாது. முதலில் ஒப்புதல் கோரிக்கையை ரத்து செய்யவும். மறைப்பது இன்னும் இயலும்.",
  "change_request.invalid":
    "அந்தக் கோரிக்கையைப் பயன்படுத்த முடியாது. உணவகத்தின் கோரிக்கையை மீண்டும் பதிவு செய்யவும்.",
  "change_request.current": "கேட்டவர்: {name}. பயன்படுத்தக்கூடிய கடைசி நேரம்: {until}.",
  "change_request.new": "புதிய கோரிக்கையைப் பதிவு செய்",
  "change_request.asked_by": "யார் கேட்டார்",
  "change_request.via": "எப்படிக் கேட்டார்",
  "change_request.via.phone": "தொலைபேசி",
  "change_request.via.whatsapp": "வாட்ஸ்அப்",
  "change_request.via.email": "மின்னஞ்சல்",
  "change_request.via.in_person": "நேரில்",
  "change_request.when": "கேட்ட நேரம் (இந்திய நேரம்)",
  "change_request.note": "அழைப்புக் குறிப்பு",
  "change_request.screenshot": "ஸ்கிரீன்ஷாட்",
  "change_request.proof_hint":
    "அழைப்புக் குறிப்பை எழுதவும், ஸ்கிரீன்ஷாட்டைச் சேர்க்கவும், அல்லது இரண்டும் செய்யவும்.",
  "change_request.record": "கோரிக்கையைப் பதிவு செய்",
  "change_request.load_failed": "கோரிக்கைகளை ஏற்ற முடியவில்லை.",
  "change_request.error.incomplete":
    "யார், எப்போது கேட்டார் என்று நிரப்பி, அழைப்புக் குறிப்பை எழுதவும் அல்லது ஸ்கிரீன்ஷாட்டைச் சேர்க்கவும்.",
  "change_request.error.invalid": "விவரங்களைச் சரிபார்க்கவும். நேரம் எதிர்காலத்தில் இருக்கக்கூடாது.",
};
