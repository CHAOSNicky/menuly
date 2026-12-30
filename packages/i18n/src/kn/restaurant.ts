import type { restaurant as english } from "../en/restaurant";

export const restaurant: Record<keyof typeof english, string> = {
  "restaurant.nav.home": "ಮುಖಪುಟ",
  "restaurant.picker.title": "ರೆಸ್ಟೋರೆಂಟ್ ಆಯ್ಕೆಮಾಡಿ",
  "restaurant.picker.help": "ನೀವು ಒಂದಕ್ಕಿಂತ ಹೆಚ್ಚು ರೆಸ್ಟೋರೆಂಟ್‌ಗಳ ಸದಸ್ಯರಾಗಿದ್ದೀರಿ. ಕೆಲಸ ಮಾಡಬೇಕಾದದ್ದನ್ನು ಆಯ್ಕೆಮಾಡಿ.",
  "restaurant.empty.title": "ಇನ್ನೂ ರೆಸ್ಟೋರೆಂಟ್ ಇಲ್ಲ",
  "restaurant.empty.body":
    "ನಿಮ್ಮ ಖಾತೆಯು ಯಾವುದೇ ರೆಸ್ಟೋರೆಂಟ್‌ನ ಸದಸ್ಯವಾಗಿಲ್ಲ. ನಿಮ್ಮನ್ನು ಆಹ್ವಾನಿಸಲು Menuly ತಂಡವನ್ನು ಅಥವಾ ನಿಮ್ಮ ರೆಸ್ಟೋರೆಂಟ್‌ನ ಮಾಲೀಕರನ್ನು ಕೇಳಿ.",
  "restaurant.closed_notice": "ಆ ರೆಸ್ಟೋರೆಂಟ್‌ಗೆ ಇನ್ನು ಮುಂದೆ ನಿಮಗೆ ಪ್ರವೇಶವಿಲ್ಲ.",
  "restaurant.load_failed": "ರೆಸ್ಟೋರೆಂಟ್ ಅನ್ನು ಲೋಡ್ ಮಾಡಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
  "restaurant.home.address": "ಸಾರ್ವಜನಿಕ ಮೆನು ವಿಳಾಸ",
  "restaurant.home.status": "ಸ್ಥಿತಿ",
  "restaurant.status.onboarding": "ಸಿದ್ಧಪಡಿಸಲಾಗುತ್ತಿದೆ",
  "restaurant.status.active": "ಸಕ್ರಿಯ",
  "restaurant.status.paused": "ವಿರಾಮದಲ್ಲಿದೆ",
  "restaurant.status.churned": "ಮುಚ್ಚಲಾಗಿದೆ",
  "restaurant.read_only": "ನಿಮ್ಮ ಮೆನು ನಿಂತಿದೆ, ಮತ್ತು ಏನನ್ನೂ ಬದಲಾಯಿಸಲು ಆಗುವುದಿಲ್ಲ. ಮತ್ತೆ ಆನ್ ಮಾಡಲು Menuly ಗೆ ತಿಳಿಸಿ.",
  "restaurant.read_only_orders":
    "ನಿಮ್ಮ ಮೆನು ನಿಂತಿದೆ. ತೆರೆದಿರುವ ಆರ್ಡರ್‌ಗಳನ್ನು ಮುಗಿಸಬಹುದು, ಹೊಸದನ್ನು ತೆಗೆದುಕೊಳ್ಳಲು ಆಗುವುದಿಲ್ಲ. ಮತ್ತೆ ಆನ್ ಮಾಡಲು Menuly ಗೆ ತಿಳಿಸಿ.",
};
