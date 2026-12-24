import type { evidence as english } from "../en/evidence";

export const evidence: Record<keyof typeof english, string> = {
  "evidence.legend": "உணவகத்தின் ஒப்புதல்",
  "evidence.hint": "உரிமையாளரோ மேலாளரோ ஆப்புக்கு வெளியே எப்படி ஒப்புக்கொண்டார் என்பதைப் பதிவு செய்யவும்.",
  "evidence.method": "எப்படி ஒப்புக்கொள்ளப்பட்டது",
  "evidence.method.choose": "தேர்வு செய்",
  "evidence.method.whatsapp": "வாட்ஸ்அப்",
  "evidence.method.phone": "தொலைபேசி அழைப்பு",
  "evidence.method.in_person": "நேரில்",
  "evidence.method.email": "மின்னஞ்சல்",
  "evidence.agreed_by": "யார் ஒப்புக்கொண்டார்",
  "evidence.agreed_by.choose": "நபரைத் தேர்வு செய்யவும்",
  "evidence.agreed_at": "ஒப்புக்கொண்ட நேரம் (இந்திய நேரம்)",
  "evidence.note": "ஒப்புக்கொண்டது பற்றிய குறிப்பு",
  "evidence.error.required": "இந்தப் புலத்தை நிரப்பவும்.",
  "evidence.error.note_invalid": "1 முதல் 2,000 எழுத்துகள் வரையிலான சாதாரண உரையை எழுதவும்.",
  "evidence.error.agreed_at_invalid":
    "எதிர்காலத்தில் இல்லாத, அனுப்பப்பட்ட பதிப்புக்கு அனுப்பிய நேரத்துக்கு முன் இல்லாத நேரத்தை உள்ளிடவும்.",
  "evidence.error.agreed_by_invalid": "உணவகத்தின் செயலில் உள்ள உரிமையாளர் அல்லது மேலாளரைத் தேர்வு செய்யவும்.",
  "evidence.error.invalid": "இந்த மதிப்பு செல்லாது.",
  "evidence.error.evidence_required": "இந்த ஒப்புதலுக்கு உணவகத்தின் சம்மதச் சான்று தேவை.",
  "evidence.error.agreed_at_future": "எதிர்காலத்தில் இல்லாத நேரத்தை உள்ளிடவும்.",
};
