import type { save as english } from "../en/save";

export const save: Record<keyof typeof english, string> = {
  "save.not_live": "सहेज लिया गया। मेनू अभी लाइव नहीं है।",
  "save.live": "सहेज लिया गया। ग्राहकों को यह एक मिनट के भीतर दिखेगा।",
  "save.paused": "सहेज लिया गया। मेनू वापस आने पर ग्राहकों को यह दिखेगा।",
  "save.offer_hidden": "ऑफ़र छिपा दिया गया है, क्योंकि वह नए दाम से कम नहीं है। आइटम: {dish}।",
  "save.stale":
    "आपके संपादन के दौरान किसी और ने यह आइटम सहेजा। आपका लिखा हुआ यहीं है। उनका बदलाव देखने के लिए नवीनतम संस्करण लोड करें।",
  "save.load_latest": "नवीनतम संस्करण लोड करें",
};
