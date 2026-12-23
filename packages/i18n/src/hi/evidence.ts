import type { evidence as english } from "../en/evidence";

export const evidence: Record<keyof typeof english, string> = {
  "evidence.legend": "रेस्तराँ की सहमति",
  "evidence.hint": "दर्ज करें कि मालिक या प्रबंधक ने ऐप के बाहर कैसे सहमति दी।",
  "evidence.method": "सहमति कैसे दी गई",
  "evidence.method.choose": "चुनें",
  "evidence.method.whatsapp": "व्हाट्सऐप",
  "evidence.method.phone": "फ़ोन कॉल",
  "evidence.method.in_person": "आमने-सामने",
  "evidence.method.email": "ईमेल",
  "evidence.agreed_by": "किसने सहमति दी",
  "evidence.agreed_by.choose": "व्यक्ति चुनें",
  "evidence.agreed_at": "सहमति का समय (भारतीय समय)",
  "evidence.note": "किस बात पर सहमति हुई, उसका नोट",
  "evidence.error.required": "इस खाने को भरें।",
  "evidence.error.note_invalid": "1 से 2,000 अक्षरों का सादा पाठ लिखें।",
  "evidence.error.agreed_at_invalid":
    "ऐसा समय डालें जो भविष्य का न हो और भेजे गए संस्करण के लिए, भेजने से पहले का न हो।",
  "evidence.error.agreed_by_invalid": "रेस्तराँ के किसी चालू मालिक या प्रबंधक को चुनें।",
  "evidence.error.invalid": "यह मान सही नहीं है।",
  "evidence.error.evidence_required": "इस मंज़ूरी के लिए रेस्तराँ की सहमति का सबूत चाहिए।",
  "evidence.error.agreed_at_future": "ऐसा समय डालें जो भविष्य का न हो।",
};
