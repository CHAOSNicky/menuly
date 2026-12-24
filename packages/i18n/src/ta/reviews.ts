import type { reviews as english } from "../en/reviews";

export const reviews: Record<keyof typeof english, string> = {
  "reviews.title": "ஆய்வுகள்",
  "reviews.link_waiting": "ஆய்வுகள் (காத்திருப்பவை: {n})",
  "reviews.list.empty": "இன்னும் ஆய்வுக் கோரிக்கைகள் இல்லை.",
  "reviews.list.load_failed": "ஆய்வுக் கோரிக்கைகளை ஏற்ற முடியவில்லை.",
  "reviews.list.sent": "அனுப்பிய தேதி: {date}",
  "reviews.list.waiting": "காத்திருப்பவை: {n}",
  "reviews.queue.state": "நிலை",
  "reviews.queue.state.open": "திறந்தவை",
  "reviews.queue.state.closed": "மூடியவை",
  "reviews.queue.empty": "இந்த வடிகட்டிகளுக்கு எந்த ஆய்வுக் கோரிக்கையும் பொருந்தவில்லை.",
  "reviews.queue.load_failed": "ஆய்வு வரிசையை ஏற்ற முடியவில்லை.",
  "reviews.queue.counts":
    "காத்திருப்பவை: {pending}, ஒப்புக்கொள்ளப்பட்டவை: {approved}, மாற்றம் கேட்கப்பட்டவை: {changes}",
  "reviews.restaurant.title": "ஆய்வுக் கோரிக்கைகள்",
  "reviews.restaurant.link": "ஆய்வுக் கோரிக்கைகள்",
  "reviews.builder.title_field": "தலைப்பு",
  "reviews.builder.error.title_required": "தலைப்பை உள்ளிடவும்.",
  "reviews.builder.error.title_invalid": "தலைப்பு 1 முதல் 100 எழுத்துகள் வரை இருக்க வேண்டும்.",
  "reviews.builder.error.version_conflict":
    "வேறொருவர் இந்தக் கோரிக்கையை மாற்றினார். சமீபத்திய பதிப்பு காட்டப்படுகிறது; சரிபார்த்து மீண்டும் முயற்சிக்கவும்.",
  "reviews.cancel": "கோரிக்கையை ரத்து செய்",
  "reviews.cancel.confirm":
    "இந்த ஆய்வுக் கோரிக்கையை ரத்து செய்யவா? காத்திருக்கும் உணவுகள் அப்படியே இருக்கும்; ஆனால் உணவகத்துக்கு இனி தெரியாது.",
  "reviews.cancel.yes": "ஆம், கோரிக்கையை ரத்து செய்",
  "reviews.cancel.keep": "கோரிக்கையை வைத்திரு",
  "reviews.cancel.done": "கோரிக்கை ரத்து செய்யப்பட்டது.",
};
