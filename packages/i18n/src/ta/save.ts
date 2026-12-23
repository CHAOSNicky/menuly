import type { save as english } from "../en/save";

export const save: Record<keyof typeof english, string> = {
  "save.not_live": "சேமிக்கப்பட்டது. மெனு இன்னும் நேரலையில் இல்லை.",
  "save.stale":
    "நீங்கள் திருத்தும்போது வேறொருவர் இந்த உருப்படியைச் சேமித்தார். நீங்கள் தட்டச்சு செய்தது இங்கேயே உள்ளது. அவர்களின் மாற்றத்தைப் பார்க்க சமீபத்திய பதிப்பை ஏற்றவும்.",
  "save.load_latest": "சமீபத்திய பதிப்பை ஏற்று",
};
