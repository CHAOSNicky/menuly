import type { role_switches as english } from "../en/role_switches";

export const role_switches: Record<keyof typeof english, string> = {
  "role_switches.title": "மேலாளர்களும் பணியாளர்களும் செய்யக்கூடியவை",
  "role_switches.link": "பங்கு அனுமதிகள்",
  "role_switches.manager.members": "மேலாளர்கள் பணியாளர்களை அழைக்கலாம், நீக்கலாம்",
  "role_switches.manager.details": "மேலாளர்கள் உணவக விவரங்களை மாற்றலாம்",
  "role_switches.staff.prices": "பணியாளர்கள் விலைகளை மாற்றலாம்",
  "role_switches.staff.availability": "பணியாளர்கள் உணவு உள்ளது அல்லது தீர்ந்தது என்று குறிக்கலாம்",
  "role_switches.staff.orders": "பணியாளர்கள் ஆர்டர் எடுக்கலாம்",
  "role_switches.staff.bills": "பணியாளர்கள் பில் தயாரிக்கலாம்",
  "role_switches.staff.sales": "பணியாளர்கள் விற்பனையைப் பார்க்கலாம்",
  "role_switches.later": "Menuly இன் இந்தப் பகுதி தயாரானதும் நடைமுறைக்கு வரும்.",
  "role_switches.load_failed": "அனுமதிகளை ஏற்ற முடியவில்லை.",
  "role_switches.failed": "அதை மாற்ற முடியவில்லை. அனுமதி முன்பிருந்தபடியே உள்ளது.",
  "role_switches.conflict": "வேறொருவர் மாற்றினார். தற்போதைய நிலை காட்டப்படுகிறது.",
};
