import type { quick as english } from "../en/quick";

export const quick: Record<keyof typeof english, string> = {
  "quick.title": "கிடைக்கும் நிலையும் விலைகளும்",
  "quick.empty": "இன்னும் உணவுகள் இல்லை.",
  "quick.available": "உள்ளது",
  "quick.available_for": "உள்ளது: {name}",
  "quick.edit_prices": "விலைகளைத் திருத்து",
  "quick.edit_prices_for": "விலைகளைத் திருத்து: {name}",
  "quick.close_prices": "மூடு",
  "quick.close_prices_for": "மூடு: {name}",
  "quick.rule": "கிடைக்காதபோது",
  "quick.rule_for": "கிடைக்காதபோது: {name}",
  "quick.rule.default": "உணவகத்தின் இயல்புநிலை ({value})",
  "quick.saved": "சேமிக்கப்பட்டது.",
  "quick.error.version_conflict":
    "வேறொருவர் இந்த உணவை மாற்றினார். சமீபத்திய மதிப்புகள் காட்டப்படுகின்றன; மீண்டும் முயற்சிக்கவும்.",
  "quick.error.forbidden": "இதை மாற்ற உங்களுக்கு அனுமதி இல்லை.",
};
