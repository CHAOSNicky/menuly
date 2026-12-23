import type { dietary as english } from "../en/dietary";

export const dietary: Record<keyof typeof english, string> = {
  "dietary.veg": "शाकाहारी",
  "dietary.non_veg": "मांसाहारी",
  "dietary.egg": "अंडा है",
  "dietary.tick": "मैंने आहार और एलर्जी का विवरण जाँच लिया है और वह सही है",
  "dietary.unconfirmed":
    "ये आहार और एलर्जी के विवरण Menuly ने भरे हैं। पुष्टि होने तक ग्राहकों को “जानकारी नहीं दी गई” दिखेगा।",
  "dietary.title": "पुष्टि के लिए आहार और एलर्जी विवरण",
  "dietary.none": "पुष्टि के लिए कुछ बाकी नहीं है।",
  "dietary.load_failed": "विवरण लोड नहीं हो सके।",
  "dietary.select": "चुनें: {name}",
  "dietary.confirm_one": "यह सही है: {name}",
  "dietary.confirm_selected": "चुने हुए की पुष्टि करें",
  "dietary.confirm_all": "सब की पुष्टि करें",
  "dietary.confirmed": "पुष्टि हो गई।",
  "dietary.changed": "बीच में कुछ बदल गया। नवीनतम दिखाया गया है; फिर जाँचें।",
  "dietary.by": "किसने पुष्टि की",
  "dietary.how": "कैसे",
  "dietary.how.phone": "फ़ोन",
  "dietary.how.whatsapp": "व्हाट्सऐप",
  "dietary.when": "पुष्टि का समय (भारतीय समय)",
  "dietary.record_missing": "किसने और कब, चुनें।",
  "dietary.waiting_count": "पुष्टि के लिए आहार विवरण: {n}",
  "dietary.approval_waiting": "मेनू आपकी मंज़ूरी का इंतज़ार कर रहा है",
};
