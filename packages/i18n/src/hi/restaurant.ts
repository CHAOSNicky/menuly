import type { restaurant as english } from "../en/restaurant";

export const restaurant: Record<keyof typeof english, string> = {
  "restaurant.nav.home": "होम",
  "restaurant.picker.title": "रेस्तराँ चुनें",
  "restaurant.picker.help": "आप एक से ज़्यादा रेस्तराँ के सदस्य हैं। जिस पर काम करना है, उसे चुनें।",
  "restaurant.empty.title": "अभी कोई रेस्तराँ नहीं",
  "restaurant.empty.body":
    "आपका खाता किसी रेस्तराँ का सदस्य नहीं है। Menuly टीम या अपने रेस्तराँ के मालिक से निमंत्रण माँगें।",
  "restaurant.closed_notice": "उस रेस्तराँ तक अब आपकी पहुँच नहीं है।",
  "restaurant.load_failed": "रेस्तराँ लोड नहीं हो सका।",
  "restaurant.home.address": "सार्वजनिक मेनू का पता",
  "restaurant.home.status": "स्थिति",
  "restaurant.status.onboarding": "तैयार किया जा रहा है",
  "restaurant.status.active": "चालू",
  "restaurant.status.paused": "रोका गया",
  "restaurant.status.churned": "बंद",
  "restaurant.read_only":
    "आपका मेनू रुका हुआ है, और कुछ भी बदला नहीं जा सकता। इसे फिर चालू करने के लिए Menuly को बताएँ।",
  "restaurant.read_only_orders":
    "आपका मेनू रुका हुआ है। आप खुले ऑर्डर पूरे कर सकते हैं, पर नए नहीं ले सकते। इसे फिर चालू करने के लिए Menuly को बताएँ।",
};
