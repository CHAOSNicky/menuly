import type { menu_approval as english } from "../en/menu_approval";

export const menu_approval: Record<keyof typeof english, string> = {
  "menu_approval.title": "मेनू को मंज़ूरी दें",
  "menu_approval.intro": "हर व्यंजन, दाम, फ़ोटो और अनुवाद जाँचें। मंज़ूरी पूरे मेनू पर लागू होती है।",
  "menu_approval.none": "आपकी मंज़ूरी के लिए कोई मेनू नहीं है।",
  "menu_approval.load_failed": "मेनू लोड नहीं हो सका।",
  "menu_approval.details": "आहार और एलर्जी का विवरण",
  "menu_approval.tick": "यह विवरण सही है: {name}",
  "menu_approval.unconfirmed":
    "{n} व्यंजनों के आहार और एलर्जी विवरण बिना पुष्टि के रहेंगे। आप बाद में पुष्टि कर सकते हैं।",
  "menu_approval.approve": "मेनू मंज़ूर करें",
  "menu_approval.changes": "बदलाव माँगें",
  "menu_approval.comment": "टिप्पणी: {name}",
  "menu_approval.add_comment": "टिप्पणी जोड़ें: {name}",
  "menu_approval.comment_needed": "कम से कम एक व्यंजन, फ़ोटो या अनुवाद पर टिप्पणी लिखें।",
  "menu_approval.correct": "खुद सुधारें: {name}",
  "menu_approval.approved": "मेनू मंज़ूर हो गया। यह अभी लाइव नहीं है।",
  "menu_approval.sent_back": "आपकी टिप्पणियाँ भेज दी गईं। Menuly मेनू सुधारकर फिर भेजेगा।",
  "menu_approval.changed": "आपके देखते समय मेनू बदल गया। इसे फिर दिखाया गया है; दोबारा जाँचें।",
  "menu_approval.closed": "यह मंज़ूरी अब खुली नहीं है।",
  "menu_approval.price_on_request": "दाम पूछने पर",
  "menu_approval.ingredients": "सामग्री: {list}",
  "menu_approval.sold_out": "व्यंजन खत्म होने पर: {rule}",
  "menu_approval.offer": "ऑफ़र: {price}",
  "menu_approval.offer_from": "ऑफ़र शुरू: {date}",
  "menu_approval.offer_until": "ऑफ़र खत्म: {date}",
  "menu_approval.add_photo_comment": "फ़ोटो पर टिप्पणी जोड़ें: {name}",
  "menu_approval.photo_comment": "फ़ोटो पर टिप्पणी: {name}",
  "menu_approval.photos_tick":
    "फ़ोटो हमारे व्यंजनों से मेल खाती हैं, और हमारी भेजी हुई फ़ोटो का उपयोग किया जा सकता है।",
  "menu_approval.photos_tick_needed": "मेनू मंज़ूर करने के लिए इस पर निशान लगाएँ।",
  "menu_approval.error.draft_save_again":
    "मंज़ूरी से पहले एक व्यंजन को फिर से सेव करना होगा। Menuly टीम से मेन्यू दोबारा भेजने को कहें।",
  "menu_approval.error.menu_empty":
    "मेनू पर कोई व्यंजन नहीं दिखेगा, इसलिए इसे मंज़ूर नहीं किया जा सकता। कोई छिपा हुआ व्यंजन या श्रेणी दिखाएँ, या किसी व्यंजन को उपलब्ध करें।",
  "menu_approval.branding": "नाम, लोगो और रूप",
  "menu_approval.slogan": "नारा: {text}",
  "menu_approval.design": "डिज़ाइन: {name}",
  "menu_approval.main_colour": "मुख्य रंग: {colour}",
  "menu_approval.accent_colour": "दूसरा रंग: {colour}",
  "menu_approval.default_colour": "डिज़ाइन का अपना रंग",
  "menu_approval.effects_on": "चलने वाले प्रभाव चालू हैं",
  "menu_approval.effects_off": "चलने वाले प्रभाव बंद हैं",
  "menu_approval.google": "Google रेटिंग: {rating}, समीक्षाएँ: {count}",
  "menu_approval.logo_alt": "लोगो: {name}",
  "menu_approval.cover_alt": "कवर तस्वीर: {name}",
  "menu_approval.pictures_tick":
    "इन तस्वीरों का इस्तेमाल करने का हक हमारा है। कवर में हमारा अपना खाना या जगह दिखती है।",
  "menu_approval.photos_and_pictures_tick":
    "फ़ोटो हमारे व्यंजनों से मेल खाती हैं, लोगो और कवर इस्तेमाल करने का हक हमारा है, और कवर में हमारा अपना खाना या जगह दिखती है।",
};
