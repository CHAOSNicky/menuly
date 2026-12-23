import type { save as english } from "../en/save";

export const save: Record<keyof typeof english, string> = {
  "save.not_live": "ಉಳಿಸಲಾಗಿದೆ. ಮೆನು ಇನ್ನೂ ಸಾರ್ವಜನಿಕವಾಗಿ ಕಾಣುವುದಿಲ್ಲ.",
  "save.stale":
    "ನೀವು ಸಂಪಾದಿಸುತ್ತಿರುವಾಗ ಬೇರೊಬ್ಬರು ಈ ಐಟಂ ಉಳಿಸಿದ್ದಾರೆ. ನೀವು ಬರೆದದ್ದು ಇಲ್ಲೇ ಇದೆ. ಅವರ ಬದಲಾವಣೆ ನೋಡಲು ಇತ್ತೀಚಿನ ಆವೃತ್ತಿ ಲೋಡ್ ಮಾಡಿ.",
  "save.load_latest": "ಇತ್ತೀಚಿನ ಆವೃತ್ತಿ ಲೋಡ್ ಮಾಡಿ",
};
