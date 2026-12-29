import type { send_menu as english } from "../en/send_menu";

export const send_menu: Record<keyof typeof english, string> = {
  "send_menu.title": "मेनू की मंज़ूरी",
  "send_menu.send": "मंज़ूरी के लिए मेनू भेजें",
  "send_menu.sent": "मालिक और प्रबंधकों को भेज दिया गया।",
  "send_menu.unchecked": "{n} अनुवाद जाँचे नहीं गए हैं और छोड़ दिए गए।",
  "send_menu.waiting": "मेनू रेस्तराँ की मंज़ूरी का इंतज़ार कर रहा है।",
  "send_menu.ended": "रेस्तराँ ने अपना मेनू मंज़ूर कर दिया है।",
  "send_menu.cancel": "अनुरोध रद्द करें",
  "send_menu.cancel_confirm": "रद्द करें? रेस्तराँ अब इस मेनू को मंज़ूर नहीं कर पाएगा।",
  "send_menu.cancel_yes": "हाँ, रद्द करें",
  "send_menu.keep": "रहने दें",
  "send_menu.person": "ज़िम्मेदार व्यक्ति",
  "send_menu.change_person": "व्यक्ति बदलें",
  "send_menu.saved": "सहेज लिया गया।",
  "send_menu.error.changes_open": "किसी व्यंजन पर टिप्पणी बाकी है। पहले उसे सुधारें।",
  "send_menu.error.menu_empty":
    "मेनू पर कोई व्यंजन नहीं दिखेगा: कोई व्यंजन जोड़ें, या छिपा हुआ या अनुपलब्ध व्यंजन दिखाएँ।",
  "send_menu.error.stale": "यह बीच में बदल गया। नवीनतम दिखाया गया है।",
  "send_menu.pick_languages": "यह भाषा अभी मेनू के लिए चुनी नहीं गई है।",
  "send_menu.pick_link": "भाषाएँ चुनें",
  "send_menu.error.draft_save_again":
    "पहले एक व्यंजन को फिर से सेव करना होगा। हाल में बदले व्यंजन खोलें, सेव दबाएँ, फिर भेजें।",
};
