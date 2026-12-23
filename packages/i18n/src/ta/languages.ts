import type { languages as english } from "../en/languages";

export const languages: Record<keyof typeof english, string> = {
  "languages.title": "மொழிகள்",
  "languages.load_failed": "மொழிகளை ஏற்ற முடியவில்லை.",
  "languages.empty": "மொழிகள் எதுவும் இல்லை.",
  "languages.count.nothing": "மொழிபெயர்க்க இன்னும் எதுவும் இல்லை.",
  "languages.count.approved": "{total} இல் {n} ஒப்புக்கொள்ளப்பட்டது",
  "languages.count.waiting": "ஒப்புதலுக்குக் காத்திருப்பவை: {n}",
  "languages.count.outdated": "மீண்டும் ஒப்புக்கொள்ள வேண்டியவை: {n}",
  "languages.count.missing": "மொழிபெயர்க்கப்படாதவை: {n}",
  "languages.open": "மொழிபெயர்ப்புகளைத் திற: {language}",
  "languages.pick": "மெனு காட்டும் மொழிகள்",
  "languages.english": "ஆங்கிலம் (எப்போதும் இயக்கத்தில்)",
  "languages.save": "மொழிகளைச் சேமி",
  "languages.saved": "சேமிக்கப்பட்டது.",
  "languages.conflict": "வேறொருவர் மொழிகளை மாற்றினார். தற்போதைய தேர்வு காட்டப்படுகிறது.",
  "languages.not_picked": "மெனு இந்த மொழியைக் காட்டுவதில்லை.",
};
