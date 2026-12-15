import type { en } from "./en";

// Kannada UI strings, written by Claude (D-28, D-104). A placeholder stands alone,
// never followed by a case suffix, because the suffix depends on the word filled in.
export const kn: Record<keyof typeof en, string> = {
  "language.label": "ಭಾಷೆ",
  "language.name.en": "ಇಂಗ್ಲಿಷ್",
  "language.name.kn": "ಕನ್ನಡ",
  "language.switch_to": "ಭಾಷೆ ಬದಲಿಸಿ: {language}",
  "language.save_failed": "ನಿಮ್ಮ ಭಾಷೆಯ ಆಯ್ಕೆಯನ್ನು ಉಳಿಸಲು ಸಾಧ್ಯವಾಗಲಿಲ್ಲ.",

  "common.loading": "ಲೋಡ್ ಆಗುತ್ತಿದೆ…",
  "common.retry": "ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ",
  "common.continue": "ಮುಂದುವರಿಸಿ",
  "common.back_to_login": "ಲಾಗಿನ್ ಪುಟಕ್ಕೆ ಹಿಂತಿರುಗಿ",

  "auth.error.generic": "ಏನೋ ತಪ್ಪಾಗಿದೆ. ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "auth.error.throttled": "ಹಲವು ಬಾರಿ ಪ್ರಯತ್ನಿಸಲಾಗಿದೆ. 15 ನಿಮಿಷ ಕಾದು ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "auth.error.busy": "ಈಗ ಹಲವರು ಲಾಗಿನ್ ಮಾಡುತ್ತಿದ್ದಾರೆ. ಕೆಲವು ಸೆಕೆಂಡುಗಳ ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "auth.error.access_closed": "ನಿಮ್ಮ ರೆಸ್ಟೋರೆಂಟ್‌ನ ಡ್ಯಾಶ್‌ಬೋರ್ಡ್ ಪ್ರವೇಶವನ್ನು ಮುಚ್ಚಲಾಗಿದೆ. Menuly ಬೆಂಬಲವನ್ನು ಸಂಪರ್ಕಿಸಿ.",
  "auth.error.password_length": "10 ರಿಂದ 128 ಅಕ್ಷರಗಳನ್ನು ಬಳಸಿ.",
  "auth.token.invalid": "ಈ ಲಿಂಕ್ ಮಾನ್ಯವಾಗಿಲ್ಲ ಅಥವಾ ಅವಧಿ ಮುಗಿದಿದೆ.",

  "auth.email.label": "ಇಮೇಲ್",
  "auth.password.label": "ಪಾಸ್‌ವರ್ಡ್",
  "auth.password.new_label": "ಹೊಸ ಪಾಸ್‌ವರ್ಡ್",
  "auth.password.hint": "10 ರಿಂದ 128 ಅಕ್ಷರಗಳು.",
  "auth.logout": "ಲಾಗೌಟ್ ಮಾಡಿ",

  "auth.login.title": "ಲಾಗಿನ್",
  "auth.login.submit": "ಲಾಗಿನ್ ಮಾಡಿ",
  "auth.login.error": "ಇಮೇಲ್ ಅಥವಾ ಪಾಸ್‌ವರ್ಡ್ ಸರಿಯಿಲ್ಲ.",
  "auth.login.forgot": "ಪಾಸ್‌ವರ್ಡ್ ಮರೆತಿರಾ?",

  "auth.totp.verify_title": "ಎರಡು ಹಂತದ ಪರಿಶೀಲನೆ",
  "auth.totp.verify_intro": "ನಿಮ್ಮ ಆಥೆಂಟಿಕೇಟರ್ ಆ್ಯಪ್‌ನಲ್ಲಿರುವ 6 ಅಂಕಿಯ ಕೋಡ್ ನಮೂದಿಸಿ.",
  "auth.totp.code_label": "ದೃಢೀಕರಣ ಕೋಡ್",
  "auth.totp.recovery_label": "ರಿಕವರಿ ಕೋಡ್",
  "auth.totp.verify_submit": "ಪರಿಶೀಲಿಸಿ",
  "auth.totp.use_recovery": "ಬದಲಿಗೆ ರಿಕವರಿ ಕೋಡ್ ಬಳಸಿ",
  "auth.totp.use_app": "ಬದಲಿಗೆ ಆಥೆಂಟಿಕೇಟರ್ ಆ್ಯಪ್ ಬಳಸಿ",
  "auth.totp.error_invalid": "ಆ ಕೋಡ್ ಸರಿಯಿಲ್ಲ ಅಥವಾ ಈಗಾಗಲೇ ಬಳಸಲಾಗಿದೆ.",

  "auth.enrol.title": "ಎರಡು ಹಂತದ ಪರಿಶೀಲನೆಯನ್ನು ಹೊಂದಿಸಿ",
  "auth.enrol.password_intro": "ಪ್ರಾರಂಭಿಸಲು ನಿಮ್ಮ ಪಾಸ್‌ವರ್ಡ್ ನಮೂದಿಸಿ.",
  "auth.enrol.preparing": "ನಿಮ್ಮ ಕೀಲಿಯನ್ನು ಸಿದ್ಧಪಡಿಸಲಾಗುತ್ತಿದೆ…",
  "auth.enrol.scan": "ನಿಮ್ಮ ಆಥೆಂಟಿಕೇಟರ್ ಆ್ಯಪ್‌ನಲ್ಲಿ ಈ QR ಕೋಡ್ ಸ್ಕ್ಯಾನ್ ಮಾಡಿ.",
  "auth.enrol.qr_alt": "ನಿಮ್ಮ ಆಥೆಂಟಿಕೇಟರ್ ಆ್ಯಪ್‌ಗಾಗಿ QR ಕೋಡ್",
  "auth.enrol.secret_intro": "ಅಥವಾ ಈ ಕೀಲಿಯನ್ನು ಕೈಯಾರೆ ನಮೂದಿಸಿ:",
  "auth.enrol.confirm_label": "ಆ್ಯಪ್‌ನಲ್ಲಿರುವ ಕೋಡ್",
  "auth.enrol.confirm_submit": "ದೃಢೀಕರಿಸಿ ಮತ್ತು ಆನ್ ಮಾಡಿ",
  "auth.enrol.already": "ನಿಮ್ಮ ಖಾತೆಗೆ ಎರಡು ಹಂತದ ಪರಿಶೀಲನೆ ಈಗಾಗಲೇ ಆನ್ ಆಗಿದೆ.",

  "auth.recovery.title": "ನಿಮ್ಮ ರಿಕವರಿ ಕೋಡ್‌ಗಳು",
  "auth.recovery.intro":
    "ನಿಮ್ಮ ಆಥೆಂಟಿಕೇಟರ್ ಆ್ಯಪ್ ಕಳೆದುಹೋದರೆ, ಈ ಪ್ರತಿಯೊಂದು ಕೋಡ್ ಒಮ್ಮೆ ಮಾತ್ರ ಕೆಲಸ ಮಾಡುತ್ತದೆ. ಇವುಗಳನ್ನು ಈಗ ಮಾತ್ರ ತೋರಿಸಲಾಗುತ್ತದೆ. ಸುರಕ್ಷಿತ ಸ್ಥಳದಲ್ಲಿ ಇಟ್ಟುಕೊಳ್ಳಿ.",
  "auth.recovery.stored": "ನಾನು ಅವುಗಳನ್ನು ಸುರಕ್ಷಿತವಾಗಿ ಇಟ್ಟುಕೊಂಡಿದ್ದೇನೆ",

  "auth.reset_request.title": "ಪಾಸ್‌ವರ್ಡ್ ಮರುಹೊಂದಿಸಿ",
  "auth.reset_request.intro": "ನಿಮ್ಮ ಇಮೇಲ್ ನಮೂದಿಸಿ. ಖಾತೆ ಇದ್ದರೆ ನಾವು ಲಿಂಕ್ ಕಳುಹಿಸುತ್ತೇವೆ.",
  "auth.reset_request.submit": "ರೀಸೆಟ್ ಲಿಂಕ್ ಕಳುಹಿಸಿ",
  "auth.reset_request.sent":
    "ಆ ಇಮೇಲ್‌ಗೆ ಖಾತೆ ಇದ್ದರೆ ರೀಸೆಟ್ ಲಿಂಕ್ ಕಳುಹಿಸಲಾಗುತ್ತದೆ. ಅದು 60 ನಿಮಿಷಗಳವರೆಗೆ ಮಾನ್ಯವಾಗಿರುತ್ತದೆ.",
  "auth.reset_complete.title": "ಹೊಸ ಪಾಸ್‌ವರ್ಡ್ ಆಯ್ಕೆಮಾಡಿ",
  "auth.reset_complete.submit": "ಪಾಸ್‌ವರ್ಡ್ ಹೊಂದಿಸಿ",
  "auth.reset_complete.done": "ನಿಮ್ಮ ಪಾಸ್‌ವರ್ಡ್ ಹೊಂದಿಸಲಾಗಿದೆ. ಅದರೊಂದಿಗೆ ಲಾಗಿನ್ ಮಾಡಿ.",
  "auth.reset_complete.request_new": "ಹೊಸ ಲಿಂಕ್ ಕೇಳಿ",

  "auth.invite.title": "ನಿಮ್ಮ ಆಹ್ವಾನವನ್ನು ಸ್ವೀಕರಿಸಿ",
  "auth.invite.name_label": "ನಿಮ್ಮ ಹೆಸರು (ಐಚ್ಛಿಕ)",
  "auth.invite.existing": "ನನಗೆ ಈಗಾಗಲೇ Menuly ಖಾತೆ ಇದೆ",
  "auth.invite.password_needed": "ನಿಮ್ಮ ಹೊಸ ಖಾತೆಗೆ ಪಾಸ್‌ವರ್ಡ್ ಆಯ್ಕೆಮಾಡಿ.",
  "auth.invite.submit": "ಆಹ್ವಾನ ಸ್ವೀಕರಿಸಿ",
  "auth.invite.done_new": "ನಿಮ್ಮ ಖಾತೆ ಸಿದ್ಧವಾಗಿದೆ. ಮುಂದುವರಿಸಲು ಲಾಗಿನ್ ಮಾಡಿ.",
  "auth.invite.done_existing": "ಆಹ್ವಾನವನ್ನು ಸ್ವೀಕರಿಸಲಾಗಿದೆ. ನಿಮ್ಮ ಈಗಿರುವ ಪಾಸ್‌ವರ್ಡ್‌ನೊಂದಿಗೆ ಲಾಗಿನ್ ಮಾಡಿ.",

  "home.restaurant.title": "ರೆಸ್ಟೋರೆಂಟ್ ಡ್ಯಾಶ್‌ಬೋರ್ಡ್",
  "home.admin.title": "ಅಡ್ಮಿನ್ ಡ್ಯಾಶ್‌ಬೋರ್ಡ್",
  "home.signed_in_as": "ಲಾಗಿನ್ ಆದವರು: {name}",
};
