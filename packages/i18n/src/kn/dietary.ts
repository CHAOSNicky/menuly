import type { dietary as english } from "../en/dietary";

export const dietary: Record<keyof typeof english, string> = {
  "dietary.veg": "ಶಾಕಾಹಾರಿ",
  "dietary.non_veg": "ಮಾಂಸಾಹಾರಿ",
  "dietary.egg": "ಮೊಟ್ಟೆ ಇದೆ",
  "dietary.tick": "ಆಹಾರ ಮತ್ತು ಅಲರ್ಜಿ ವಿವರಗಳನ್ನು ಪರಿಶೀಲಿಸಿದ್ದೇನೆ, ಅವು ಸರಿಯಾಗಿವೆ",
  "dietary.unconfirmed":
    "ಈ ಆಹಾರ ಮತ್ತು ಅಲರ್ಜಿ ವಿವರಗಳನ್ನು Menuly ನಮೂದಿಸಿದೆ. ದೃಢೀಕರಿಸುವವರೆಗೆ ಗ್ರಾಹಕರಿಗೆ “ನೀಡಿಲ್ಲ” ಎಂದು ಕಾಣುತ್ತದೆ.",
};
