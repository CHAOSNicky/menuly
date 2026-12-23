import type { languages as english } from "../en/languages";

export const languages: Record<keyof typeof english, string> = {
  "languages.title": "ಭಾಷೆಗಳು",
  "languages.later_approvals":
    "ಬದಲಾವಣೆ ಮುಂದಿನ ಅನುಮೋದನೆಗಳಿಗೆ ಅನ್ವಯಿಸುತ್ತದೆ. ಈಗಾಗಲೇ ಅನುಮೋದಿಸಿದ ಅನುವಾದಗಳು ಅನುಮೋದಿತವಾಗಿಯೇ ಉಳಿಯುತ್ತವೆ.",
  "languages.who_approves": "ಅನುಮೋದಿಸುವವರು: {language}",
  "languages.approver.restaurant": "ನಿಮ್ಮ ರೆಸ್ಟೋರೆಂಟ್ ಅನುಮೋದಿಸುತ್ತದೆ",
  "languages.approver.restaurant_team": "ರೆಸ್ಟೋರೆಂಟ್ ಅನುಮೋದಿಸುತ್ತದೆ",
  "languages.approver.menuly": "Menuly ಅನುಮೋದಿಸುತ್ತದೆ",
  "languages.saved": "ಉಳಿಸಲಾಗಿದೆ.",
  "languages.conflict": "ಬೇರೆಯವರು ಇದನ್ನು ಬದಲಿಸಿದ್ದಾರೆ. ಈಗಿನ ಆಯ್ಕೆಯನ್ನು ತೋರಿಸಲಾಗಿದೆ.",
  "languages.save_failed": "ನಿಮ್ಮ ಆಯ್ಕೆಯನ್ನು ಉಳಿಸಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
  "languages.load_failed": "ಭಾಷೆಗಳನ್ನು ಲೋಡ್ ಮಾಡಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
  "languages.empty": "ಯಾವುದೇ ಭಾಷೆಗಳಿಲ್ಲ.",
  "languages.count.nothing": "ಇನ್ನೂ ಅನುವಾದಿಸಲು ಏನೂ ಇಲ್ಲ.",
  "languages.count.approved": "ಅನುಮೋದಿಸಲಾಗಿದೆ: {n} / {total}",
  "languages.count.waiting": "ಅನುಮೋದನೆಗಾಗಿ ಕಾಯುತ್ತಿರುವವು: {n}",
  "languages.count.outdated": "ಮತ್ತೆ ಅನುಮೋದಿಸಬೇಕಾದವು: {n}",
  "languages.count.missing": "ಅನುವಾದಿಸದಿರುವವು: {n}",
  "languages.open": "ಅನುವಾದಗಳನ್ನು ತೆರೆಯಿರಿ: {language}",
};
