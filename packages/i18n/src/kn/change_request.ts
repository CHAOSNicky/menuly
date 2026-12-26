import type { change_request as english } from "../en/change_request";

export const change_request: Record<keyof typeof english, string> = {
  "change_request.title": "ರೆಸ್ಟೋರೆಂಟ್‌ನ ವಿನಂತಿ",
  "change_request.locked":
    "ಮೆನು ಬದಲಿಸುವ ಮೊದಲು ರೆಸ್ಟೋರೆಂಟ್‌ನ ವಿನಂತಿಯನ್ನು ದಾಖಲಿಸಿ. ತಿನಿಸು ಅಥವಾ ವರ್ಗವನ್ನು ಮರೆಮಾಡಲು ಅಗತ್ಯವಿಲ್ಲ.",
  "change_request.waiting":
    "ಮೆನು ರೆಸ್ಟೋರೆಂಟ್‌ನ ಅನುಮೋದನೆಗಾಗಿ ಕಾಯುತ್ತಿದೆ, ಆದ್ದರಿಂದ ಬದಲಿಸಲಾಗದು. ಮೊದಲು ಅನುಮೋದನೆ ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಿ. ಮರೆಮಾಡುವುದು ಸಾಧ್ಯ.",
  "change_request.invalid": "ಆ ವಿನಂತಿಯನ್ನು ಬಳಸಲಾಗದು. ರೆಸ್ಟೋರೆಂಟ್‌ನ ವಿನಂತಿಯನ್ನು ಮತ್ತೆ ದಾಖಲಿಸಿ.",
  "change_request.current": "ವಿನಂತಿಸಿದವರು: {name}. ಬಳಸಬಹುದಾದ ಕೊನೆಯ ಸಮಯ: {until}.",
  "change_request.new": "ಹೊಸ ವಿನಂತಿ ದಾಖಲಿಸಿ",
  "change_request.asked_by": "ಯಾರು ಕೇಳಿದರು",
  "change_request.via": "ಹೇಗೆ ಕೇಳಿದರು",
  "change_request.via.phone": "ಫೋನ್",
  "change_request.via.whatsapp": "ವಾಟ್ಸ್‌ಆ್ಯಪ್",
  "change_request.via.email": "ಇಮೇಲ್",
  "change_request.via.in_person": "ನೇರವಾಗಿ",
  "change_request.when": "ಕೇಳಿದ ಸಮಯ (ಭಾರತೀಯ ಸಮಯ)",
  "change_request.note": "ಕರೆಯ ಟಿಪ್ಪಣಿ",
  "change_request.screenshot": "ಸ್ಕ್ರೀನ್‌ಶಾಟ್",
  "change_request.proof_hint": "ಕರೆಯ ಟಿಪ್ಪಣಿ ಬರೆಯಿರಿ, ಸ್ಕ್ರೀನ್‌ಶಾಟ್ ಸೇರಿಸಿ, ಅಥವಾ ಎರಡೂ.",
  "change_request.record": "ವಿನಂತಿ ದಾಖಲಿಸಿ",
  "change_request.load_failed": "ವಿನಂತಿಗಳು ಲೋಡ್ ಆಗಲಿಲ್ಲ.",
  "change_request.error.incomplete":
    "ಯಾರು, ಯಾವಾಗ ಕೇಳಿದರು ಎಂದು ತುಂಬಿ, ಕರೆಯ ಟಿಪ್ಪಣಿ ಬರೆಯಿರಿ ಅಥವಾ ಸ್ಕ್ರೀನ್‌ಶಾಟ್ ಸೇರಿಸಿ.",
  "change_request.error.invalid": "ವಿವರಗಳನ್ನು ಪರಿಶೀಲಿಸಿ. ಸಮಯ ಭವಿಷ್ಯದಲ್ಲಿರಬಾರದು.",
};
