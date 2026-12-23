import type { notices as english } from "../en/notices";

export const notices: Record<keyof typeof english, string> = {
  "notices.title": "Menuly के किए बदलाव",
  "notices.link": "Menuly के सभी बदलाव देखें",
  "notices.none": "Menuly ने कुछ नहीं बदला है।",
  "notices.load_failed": "बदलाव लोड नहीं हो सके।",
  "notices.more": "पुराने बदलाव दिखाएँ",
  "notices.asked": "अनुरोध: {name}, {when}",
  "notices.no_request": "अनुरोध की ज़रूरत नहीं थी",
  "notices.whole_menu": "मेनू",
  "notices.from_to": "पहले: {from}, अब: {to}",
  "notices.kind.text": "पाठ बदला",
  "notices.kind.price": "दाम बदला",
  "notices.kind.availability": "उपलब्धता बदली",
  "notices.kind.structure": "मेनू की बनावट बदली",
  "notices.kind.visibility": "दिखाया या छिपाया",
  "notices.kind.settings": "मेनू सेटिंग बदली",
  "notices.kind.translation": "अनुवाद बदला",
  "notices.kind.languages": "मेनू की भाषाएँ बदलीं",
  "notices.kind.dietary": "आहार विवरण की पुष्टि",
};
