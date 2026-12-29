import type { shell as english } from "../en/shell";

export const shell: Record<keyof typeof english, string> = {
  "shell.skip": "உள்ளடக்கத்துக்குச் செல்",
  "shell.nav.label": "முதன்மை வழிசெலுத்தல்",
  "shell.restaurant_label": "உணவகம்: {name}",
  "shell.account.link": "கணக்கு",
  "shell.account.title": "உங்கள் கணக்கு",
  "shell.account.name": "பெயர்",
  "shell.account.email": "மின்னஞ்சல்",
  "shell.account.totp_setup": "இரு-படி சரிபார்ப்பை அமைக்கவும்",
  "shell.account.totp_hint":
    "உணவகக் கணக்குகளுக்கு இது விருப்பம். ஒவ்வொரு உள்நுழைவிலும் உங்கள் தொலைபேசியில் உள்ள குறியீட்டைக் கேட்கும்.",
  "shell.account.totp_on": "இரு-படி சரிபார்ப்பு இயக்கத்தில் உள்ளது.",
  "shell.not_found.title": "பக்கம் கிடைக்கவில்லை",
  "shell.not_found.back": "தொடக்கப் பக்கத்துக்குச் செல்",
  "shell.forbidden.title": "இந்தப் பக்கத்தைத் திறக்க உங்களுக்கு அனுமதி இல்லை",
  "shell.menu": "பட்டி",
  "shell.more": "மேலும்",
  "shell.restaurants": "உங்கள் உணவகங்கள்",
};
