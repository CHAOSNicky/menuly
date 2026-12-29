import type { shell as english } from "../en/shell";

export const shell: Record<keyof typeof english, string> = {
  "shell.skip": "सीधे सामग्री पर जाएँ",
  "shell.nav.label": "मुख्य मेनू",
  "shell.restaurant_label": "रेस्तराँ: {name}",
  "shell.account.link": "खाता",
  "shell.account.title": "आपका खाता",
  "shell.account.name": "नाम",
  "shell.account.email": "ईमेल",
  "shell.account.totp_setup": "दो-चरणीय सत्यापन चालू करें",
  "shell.account.totp_hint": "रेस्तराँ खातों के लिए वैकल्पिक। हर लॉग इन पर यह आपके फ़ोन का कोड माँगता है।",
  "shell.account.totp_on": "दो-चरणीय सत्यापन चालू है।",
  "shell.not_found.title": "पेज नहीं मिला",
  "shell.not_found.back": "शुरू के पेज पर जाएँ",
  "shell.forbidden.title": "आपको यह पेज खोलने की अनुमति नहीं है",
  "shell.menu": "मेन्यू",
  "shell.more": "और",
  "shell.restaurants": "आपके रेस्तराँ",
};
