import type { reviews as english } from "../en/reviews";

export const reviews: Record<keyof typeof english, string> = {
  "reviews.title": "ಪರಿಶೀಲನೆಗಳು",
  "reviews.link_waiting": "ಪರಿಶೀಲನೆಗಳು (ಕಾಯುತ್ತಿರುವುದು: {n})",
  "reviews.list.empty": "ಇನ್ನೂ ಯಾವುದೇ ಪರಿಶೀಲನೆ ವಿನಂತಿ ಇಲ್ಲ.",
  "reviews.list.load_failed": "ಪರಿಶೀಲನೆ ವಿನಂತಿಗಳನ್ನು ಲೋಡ್ ಮಾಡಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
  "reviews.list.sent": "ಕಳುಹಿಸಿದ ದಿನ: {date}",
  "reviews.list.waiting": "ಕಾಯುತ್ತಿರುವುದು: {n}",
  "reviews.queue.state": "ಸ್ಥಿತಿ",
  "reviews.queue.state.open": "ತೆರೆದಿರುವುದು",
  "reviews.queue.state.closed": "ಮುಚ್ಚಿರುವುದು",
  "reviews.queue.empty": "ಈ ಫಿಲ್ಟರ್‌ಗಳಿಗೆ ಹೊಂದುವ ಪರಿಶೀಲನೆ ವಿನಂತಿ ಇಲ್ಲ.",
  "reviews.queue.load_failed": "ಪರಿಶೀಲನೆ ಸರತಿಯನ್ನು ಲೋಡ್ ಮಾಡಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
  "reviews.queue.counts": "ಕಾಯುತ್ತಿರುವುದು: {pending}, ಅನುಮೋದಿತ: {approved}, ಬದಲಾವಣೆ ಕೋರಿದ್ದು: {changes}",
  "reviews.restaurant.title": "ಪರಿಶೀಲನೆ ವಿನಂತಿಗಳು",
  "reviews.restaurant.link": "ಪರಿಶೀಲನೆ ವಿನಂತಿಗಳು",
  "reviews.builder.title_field": "ಶೀರ್ಷಿಕೆ",
  "reviews.builder.error.title_required": "ಶೀರ್ಷಿಕೆಯನ್ನು ನಮೂದಿಸಿ.",
  "reviews.builder.error.title_invalid": "ಶೀರ್ಷಿಕೆ 1 ರಿಂದ 100 ಅಕ್ಷರಗಳ ನಡುವೆ ಇರಬೇಕು.",
  "reviews.builder.error.version_conflict":
    "ಬೇರೆಯವರು ಈ ವಿನಂತಿಯನ್ನು ಬದಲಾಯಿಸಿದ್ದಾರೆ. ಇತ್ತೀಚಿನ ಆವೃತ್ತಿ ತೋರಿಸಲಾಗಿದೆ; ಪರಿಶೀಲಿಸಿ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "reviews.cancel": "ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಿ",
  "reviews.cancel.confirm":
    "ಈ ಪರಿಶೀಲನೆ ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಬೇಕೇ? ಇನ್ನೂ ಕಾಯುತ್ತಿರುವ ಐಟಂಗಳು ಹಾಗೆಯೇ ಉಳಿಯುತ್ತವೆ, ಆದರೆ ರೆಸ್ಟೋರೆಂಟ್‌ಗೆ ಅವು ಇನ್ನು ಕಾಣುವುದಿಲ್ಲ.",
  "reviews.cancel.yes": "ಹೌದು, ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಿ",
  "reviews.cancel.keep": "ವಿನಂತಿಯನ್ನು ಉಳಿಸಿಕೊಳ್ಳಿ",
  "reviews.cancel.done": "ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಲಾಗಿದೆ.",
};
