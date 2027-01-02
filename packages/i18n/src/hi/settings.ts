import type { settings as english } from "../en/settings";

export const settings: Record<keyof typeof english, string> = {
  "settings.title": "मेनू सेटिंग",
  "settings.tax.legend": "कर कैसे दिखाएँ",
  "settings.tax.inclusive": "दामों में कर शामिल है",
  "settings.tax.exclusive": "दामों में कर शामिल नहीं है",
  "settings.tax.not_specified": "कर नहीं बताया गया",
  "settings.tax.save": "कर का तरीका सहेजें",
  "settings.tax.saved": "कर का तरीका सहेज लिया गया।",
  "settings.default.legend": "जब कोई व्यंजन उपलब्ध न हो",
  "settings.default.save": "डिफ़ॉल्ट सहेजें",
  "settings.default.saved": "डिफ़ॉल्ट सहेज लिया गया।",
  "settings.error.version_conflict": "किसी और ने सेटिंग बदलीं। नवीनतम मान दिखाए गए हैं; फिर कोशिश करें।",
  "settings.search.legend": "सर्च इंजन",
  "settings.search.label": "इस मेनू को Google जैसे सर्च इंजन में दिखाएँ",
  "settings.search.save": "सर्च सेटिंग सहेजें",
  "settings.search.saved": "सर्च सेटिंग सहेज ली गई।",
  "settings.search.on": "सर्च इंजन में दिखता है",
  "settings.search.off": "सर्च इंजन में नहीं दिखता",
};
