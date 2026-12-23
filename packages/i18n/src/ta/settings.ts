import type { settings as english } from "../en/settings";

export const settings: Record<keyof typeof english, string> = {
  "settings.title": "மெனு அமைப்புகள்",
  "settings.tax.legend": "வரி காட்சி",
  "settings.tax.inclusive": "விலைகளில் வரி அடங்கும்",
  "settings.tax.exclusive": "விலைகளில் வரி அடங்காது",
  "settings.tax.not_specified": "வரி குறிப்பிடப்படவில்லை",
  "settings.tax.save": "வரி காட்சியைச் சேமி",
  "settings.tax.saved": "வரி காட்சி சேமிக்கப்பட்டது.",
  "settings.default.legend": "உணவு கிடைக்காதபோது",
  "settings.default.save": "இயல்புநிலையைச் சேமி",
  "settings.default.saved": "இயல்புநிலை சேமிக்கப்பட்டது.",
  "settings.error.version_conflict":
    "வேறொருவர் அமைப்புகளை மாற்றினார். சமீபத்திய மதிப்புகள் காட்டப்படுகின்றன; மீண்டும் முயற்சிக்கவும்.",
};
