import type { reviews as english } from "../en/reviews";

export const reviews: Record<keyof typeof english, string> = {
  "reviews.title": "जाँच अनुरोध",
  "reviews.link_waiting": "जाँच अनुरोध ({n} इंतज़ार में)",
  "reviews.list.empty": "अभी कोई जाँच अनुरोध नहीं है।",
  "reviews.list.load_failed": "जाँच अनुरोध लोड नहीं हो सके।",
  "reviews.list.sent": "भेजने की तारीख़: {date}",
  "reviews.list.waiting": "इंतज़ार में: {n}",
  "reviews.queue.state": "स्थिति",
  "reviews.queue.state.open": "खुले",
  "reviews.queue.state.closed": "बंद",
  "reviews.queue.empty": "इन फ़िल्टर से कोई जाँच अनुरोध नहीं मिला।",
  "reviews.queue.load_failed": "जाँच की कतार लोड नहीं हो सकी।",
  "reviews.queue.counts": "इंतज़ार में: {pending}, मंज़ूर: {approved}, बदलाव माँगे गए: {changes}",
  "reviews.restaurant.title": "जाँच अनुरोध",
  "reviews.restaurant.link": "जाँच अनुरोध",
  "reviews.builder.title_field": "शीर्षक",
  "reviews.builder.error.title_required": "शीर्षक डालें।",
  "reviews.builder.error.title_invalid": "शीर्षक 1 से 100 अक्षरों का होना चाहिए।",
  "reviews.builder.error.version_conflict":
    "किसी और ने यह अनुरोध बदला। नवीनतम संस्करण दिखाया गया है; जाँचकर फिर कोशिश करें।",
  "reviews.cancel": "अनुरोध रद्द करें",
  "reviews.cancel.confirm":
    "यह जाँच अनुरोध रद्द करें? इंतज़ार वाले व्यंजन वैसे ही रहते हैं, पर रेस्तराँ को अब नहीं दिखते।",
  "reviews.cancel.yes": "हाँ, अनुरोध रद्द करें",
  "reviews.cancel.keep": "अनुरोध रहने दें",
  "reviews.cancel.done": "अनुरोध रद्द हो गया।",
};
