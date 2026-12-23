import type { prices as english } from "../en/prices";

export const prices: Record<keyof typeof english, string> = {
  "prices.title": "ಬೆಲೆಗಳು",
  "prices.mode": "ಬೆಲೆಯ ಪ್ರಕಾರ",
  "prices.mode.listed": "ಪಟ್ಟಿ ಮಾಡಿದ ಬೆಲೆ",
  "prices.mode.on_request": "ಬೆಲೆ ಕೇಳಿದಾಗ",
  "prices.on_request_note": "ಬೆಲೆ ತೋರಿಸುವುದಿಲ್ಲ. ಅತಿಥಿಗಳು ರೆಸ್ಟೋರೆಂಟ್ ಅನ್ನು ಕೇಳುತ್ತಾರೆ.",
  "prices.label": "ಲೇಬಲ್, ಬೆಲೆ {n}",
  "prices.label.none": "ಲೇಬಲ್ ಇಲ್ಲ",
  "prices.label.custom": "ನಿಮ್ಮ ಲೇಬಲ್",
  "prices.custom": "ಲೇಬಲ್ ಪಠ್ಯ, ಬೆಲೆ {n}",
  "prices.amount": "ಮೊತ್ತ (ರೂಪಾಯಿ), ಬೆಲೆ {n}",
  "prices.add": "ಬೆಲೆ ಸೇರಿಸಿ",
  "prices.remove": "ಬೆಲೆ ತೆಗೆಯಿರಿ: {n}",
  "prices.max": "ಗರಿಷ್ಠ 6 ಬೆಲೆಗಳನ್ನು ಸೇರಿಸಬಹುದು.",
  "prices.save": "ಬೆಲೆಗಳನ್ನು ಉಳಿಸಿ",
  "prices.saved": "ಬೆಲೆಗಳನ್ನು ಉಳಿಸಲಾಗಿದೆ.",
  "prices.error.amount_invalid": "120 ಅಥವಾ 120.50 ರಂತೆ ಮೊತ್ತವನ್ನು ನಮೂದಿಸಿ.",
  "prices.error.amount_zero": "ಮೊತ್ತ ₹0 ಕ್ಕಿಂತ ಹೆಚ್ಚಿರಬೇಕು.",
  "prices.error.amount_too_large": "ಮೊತ್ತ ₹10,00,000 ಕ್ಕಿಂತ ಹೆಚ್ಚಿರಬಾರದು.",
  "prices.error.label_required": "ಎರಡು ಅಥವಾ ಹೆಚ್ಚು ಬೆಲೆಗಳಿದ್ದರೆ, ಪ್ರತಿಯೊಂದಕ್ಕೂ ಲೇಬಲ್ ಬೇಕು.",
  "prices.error.label_duplicate": "ಪ್ರತಿ ಬೆಲೆಗೂ ಬೇರೆ ಲೇಬಲ್ ಬೇಕು.",
  "prices.error.label_invalid": "ಸಾಮಾನ್ಯ ಲೇಬಲ್ ಆರಿಸಿ, ಅಥವಾ 1 ರಿಂದ 30 ಅಕ್ಷರಗಳ ಲೇಬಲ್ ಬರೆಯಿರಿ.",
  "prices.error.entries_count": "1 ರಿಂದ 6 ಬೆಲೆಗಳನ್ನು ನಮೂದಿಸಿ.",
  "prices.error.version_conflict":
    "ಬೇರೊಬ್ಬರು ಈ ಬೆಲೆಗಳನ್ನು ಬದಲಿಸಿದ್ದಾರೆ. ಇತ್ತೀಚಿನ ಬೆಲೆಗಳನ್ನು ತೋರಿಸಲಾಗಿದೆ; ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "prices.error.forbidden": "ಬೆಲೆಗಳನ್ನು ಬದಲಿಸಲು ನಿಮಗೆ ಅನುಮತಿ ಇಲ್ಲ.",
};
