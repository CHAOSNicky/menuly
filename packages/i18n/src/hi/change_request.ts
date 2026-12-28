import type { change_request as english } from "../en/change_request";

export const change_request: Record<keyof typeof english, string> = {
  "change_request.title": "रेस्तराँ का अनुरोध",
  "change_request.locked":
    "मेनू बदलने से पहले रेस्तराँ का अनुरोध दर्ज करें। किसी व्यंजन या श्रेणी को छिपाने के लिए इसकी ज़रूरत नहीं है।",
  "change_request.waiting":
    "मेनू रेस्तराँ की मंज़ूरी का इंतज़ार कर रहा है, इसलिए बदला नहीं जा सकता। पहले मंज़ूरी का अनुरोध रद्द करें। छिपाना अब भी संभव है।",
  "change_request.invalid": "उस अनुरोध का उपयोग नहीं हो सकता। रेस्तराँ का अनुरोध फिर से दर्ज करें।",
  "change_request.current": "अनुरोध करने वाले: {name}. {until} तक उपयोग किया जा सकता है।",
  "change_request.new": "नया अनुरोध दर्ज करें",
  "change_request.asked_by": "किसने कहा",
  "change_request.via": "कैसे कहा",
  "change_request.via.phone": "फ़ोन",
  "change_request.via.whatsapp": "व्हाट्सऐप",
  "change_request.via.email": "ईमेल",
  "change_request.via.in_person": "आमने-सामने",
  "change_request.when": "कब कहा (भारतीय समय)",
  "change_request.note": "कॉल का नोट",
  "change_request.screenshot": "स्क्रीनशॉट",
  "change_request.proof_hint": "कॉल का नोट लिखें, स्क्रीनशॉट जोड़ें, या दोनों करें।",
  "change_request.record": "अनुरोध दर्ज करें",
  "change_request.load_failed": "अनुरोध लोड नहीं हो सके।",
  "change_request.error.incomplete": "किसने और कब कहा भरें, और कॉल का नोट लिखें या स्क्रीनशॉट जोड़ें।",
  "change_request.error.invalid": "विवरण जाँचें। समय भविष्य का नहीं हो सकता।",
};
