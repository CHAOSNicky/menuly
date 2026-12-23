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
  "reviews.new": "ಹೊಸ ಪರಿಶೀಲನೆ ವಿನಂತಿ",
  "reviews.builder.title_new": "ಹೊಸ ಪರಿಶೀಲನೆ ವಿನಂತಿ",
  "reviews.builder.title_edit": "ಪರಿಶೀಲನೆ ವಿನಂತಿ (ಕರಡು)",
  "reviews.builder.title_field": "ಶೀರ್ಷಿಕೆ",
  "reviews.builder.items": "ಪರಿಶೀಲಿಸಬೇಕಾದ ಐಟಂಗಳು",
  "reviews.builder.items_empty": "ಯಾವ ಐಟಂಗೂ ತೆರೆದ ಆವೃತ್ತಿ ಇಲ್ಲ.",
  "reviews.builder.load_failed": "ಐಟಂಗಳು ಮತ್ತು ತಂಡದ ಸದಸ್ಯರನ್ನು ಲೋಡ್ ಮಾಡಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",
  "reviews.builder.save": "ಉಳಿಸಿ",
  "reviews.builder.send": "ರೆಸ್ಟೋರೆಂಟ್‌ಗೆ ಕಳುಹಿಸಿ",
  "reviews.builder.saved": "ಉಳಿಸಲಾಗಿದೆ.",
  "reviews.builder.error.title_required": "ಶೀರ್ಷಿಕೆಯನ್ನು ನಮೂದಿಸಿ.",
  "reviews.builder.error.title_invalid": "ಶೀರ್ಷಿಕೆ 1 ರಿಂದ 100 ಅಕ್ಷರಗಳ ನಡುವೆ ಇರಬೇಕು.",
  "reviews.builder.error.revisions_required": "ಕನಿಷ್ಠ ಒಂದು ಐಟಂ ಆಯ್ಕೆಮಾಡಿ.",
  "reviews.builder.error.too_many_revisions": "ಗರಿಷ್ಠ 300 ಐಟಂಗಳನ್ನು ಆಯ್ಕೆಮಾಡಬಹುದು.",
  "reviews.builder.error.revisions_changed":
    "ನೀವು ಈ ಪುಟವನ್ನು ತೆರೆದ ನಂತರ ಒಂದು ಐಟಂ ಬದಲಾಯಿತು. ಪಟ್ಟಿಯನ್ನು ಹೊಸದಾಗಿ ಲೋಡ್ ಮಾಡಲಾಗಿದೆ; ಪರಿಶೀಲಿಸಿ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "reviews.builder.error.version_conflict":
    "ಬೇರೆಯವರು ಈ ವಿನಂತಿಯನ್ನು ಬದಲಾಯಿಸಿದ್ದಾರೆ. ಇತ್ತೀಚಿನ ಆವೃತ್ತಿ ತೋರಿಸಲಾಗಿದೆ; ಪರಿಶೀಲಿಸಿ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "reviews.builder.error.review_state": "ಈ ವಿನಂತಿಯನ್ನು ಇನ್ನು ಬದಲಾಯಿಸಲು ಸಾಧ್ಯವಿಲ್ಲ.",
  "reviews.builder.error.target_not_open":
    "ಒಂದು ಐಟಂ ಇನ್ನು ಪರಿಶೀಲನೆಗೆ ತೆರೆದಿಲ್ಲ. ಪಟ್ಟಿಯನ್ನು ಹೊಸದಾಗಿ ಲೋಡ್ ಮಾಡಲಾಗಿದೆ; ಐಟಂಗಳನ್ನು ಪರಿಶೀಲಿಸಿ ಮತ್ತೆ ಕಳುಹಿಸಿ.",
  "reviews.builder.error.target_in_open_review":
    "ಒಂದು ಐಟಂ ಈಗಾಗಲೇ ಕಳುಹಿಸಿದ ಇನ್ನೊಂದು ವಿನಂತಿಯಲ್ಲಿ ಕಾಯುತ್ತಿದೆ. ಪಟ್ಟಿಯನ್ನು ಹೊಸದಾಗಿ ಲೋಡ್ ಮಾಡಲಾಗಿದೆ; ಐಟಂಗಳನ್ನು ಪರಿಶೀಲಿಸಿ ಮತ್ತೆ ಕಳುಹಿಸಿ.",
  "reviews.cancel": "ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಿ",
  "reviews.cancel.confirm":
    "ಈ ಪರಿಶೀಲನೆ ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಬೇಕೇ? ಇನ್ನೂ ಕಾಯುತ್ತಿರುವ ಐಟಂಗಳು ಹಾಗೆಯೇ ಉಳಿಯುತ್ತವೆ, ಆದರೆ ರೆಸ್ಟೋರೆಂಟ್‌ಗೆ ಅವು ಇನ್ನು ಕಾಣುವುದಿಲ್ಲ.",
  "reviews.cancel.yes": "ಹೌದು, ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಿ",
  "reviews.cancel.keep": "ವಿನಂತಿಯನ್ನು ಉಳಿಸಿಕೊಳ್ಳಿ",
  "reviews.cancel.done": "ವಿನಂತಿಯನ್ನು ರದ್ದುಮಾಡಲಾಗಿದೆ.",
};
