import type { role_switches as english } from "../en/role_switches";

export const role_switches: Record<keyof typeof english, string> = {
  "role_switches.title": "प्रबंधक और कर्मचारी क्या कर सकते हैं",
  "role_switches.link": "भूमिका की अनुमतियाँ",
  "role_switches.manager.members": "प्रबंधक कर्मचारियों को आमंत्रित और हटा सकते हैं",
  "role_switches.manager.details": "प्रबंधक रेस्तराँ का विवरण बदल सकते हैं",
  "role_switches.staff.prices": "कर्मचारी दाम बदल सकते हैं",
  "role_switches.staff.availability": "कर्मचारी व्यंजन को उपलब्ध या खत्म बता सकते हैं",
  "role_switches.staff.orders": "कर्मचारी ऑर्डर ले सकते हैं",
  "role_switches.staff.bills": "कर्मचारी बिल बना सकते हैं",
  "role_switches.staff.sales": "कर्मचारी बिक्री देख सकते हैं",
  "role_switches.later": "Menuly का यह हिस्सा तैयार होने पर लागू होगा।",
  "role_switches.load_failed": "अनुमतियाँ लोड नहीं हो सकीं।",
  "role_switches.failed": "वह बदला नहीं जा सका। अनुमति पहले जैसी है।",
  "role_switches.conflict": "किसी और ने इसे बदला। मौजूदा स्थिति दिखाई गई है।",
};
