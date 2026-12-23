import type { offers as english } from "../en/offers";

export const offers: Record<keyof typeof english, string> = {
  "offers.title": "ಆಫರ್ ಬೆಲೆಗಳು",
  "offers.hint": "ಐಚ್ಛಿಕ. ಆಫರ್ ಬೆಲೆ ಸಾಮಾನ್ಯ ಬೆಲೆಯ ಪಕ್ಕದಲ್ಲಿ ತೋರಿಸಲಾಗುತ್ತದೆ ಮತ್ತು ಅದಕ್ಕಿಂತ ಕಡಿಮೆ ಇರಬೇಕು.",
  "offers.entry": "ಬೆಲೆ {n}",
  "offers.amount": "ಆಫರ್ ಬೆಲೆ, ರೂಪಾಯಿಗಳಲ್ಲಿ: {label}",
  "offers.regular": "ಸಾಮಾನ್ಯ ಬೆಲೆ: {price}",
  "offers.from": "ಆಫರ್ ಆರಂಭ (ಭಾರತೀಯ ಸಮಯ)",
  "offers.to": "ಆಫರ್ ಅಂತ್ಯ (ಭಾರತೀಯ ಸಮಯ)",
  "offers.error.amount_invalid": "99 ಅಥವಾ 99.50 ನಂತಹ, ₹0 ಕ್ಕಿಂತ ಹೆಚ್ಚಿನ ಮೊತ್ತ ನಮೂದಿಸಿ.",
  "offers.error.not_below_price": "ಆಫರ್ ಬೆಲೆ ಸಾಮಾನ್ಯ ಬೆಲೆಗಿಂತ ಕಡಿಮೆ ಇರಬೇಕು.",
  "offers.error.entry_unknown": "ಈ ಬೆಲೆ ಈಗ ಇಲ್ಲ. ಇತ್ತೀಚಿನ ಬೆಲೆಗಳನ್ನು ತೋರಿಸಲಾಗಿದೆ; ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "offers.error.duplicate": "ಒಂದು ಬೆಲೆಗೆ ಒಂದೇ ಆಫರ್ ಇರಬಹುದು.",
  "offers.error.not_allowed": "ಬೆಲೆ ಕೇಳಿದಾಗ ಎಂದಿರುವ ಐಟಂಗೆ ಆಫರ್ ಇರುವುದಿಲ್ಲ.",
  "offers.error.dates_invalid": "ಅಂತ್ಯ ಆರಂಭದ ನಂತರ ಇರಬೇಕು.",
  "offers.error.dates_without_offer": "ದಿನಾಂಕಗಳಿಗೆ ಕನಿಷ್ಠ ಒಂದು ಆಫರ್ ಬೆಲೆ ಬೇಕು.",
  "offers.error.date_invalid": "ಸರಿಯಾದ ದಿನಾಂಕ ಮತ್ತು ಸಮಯ ನಮೂದಿಸಿ.",
};
