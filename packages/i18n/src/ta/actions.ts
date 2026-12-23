import type { actions as english } from "../en/actions";

export const actions: Record<keyof typeof english, string> = {
  "actions.title": "ஆய்வுச் செயல்கள்",
  "actions.approve": "ஒப்புக்கொள்",
  "actions.request_changes": "மாற்றங்களைக் கேள்",
  "actions.withdraw": "திரும்பப் பெறு",
  "actions.confirm": "உறுதிசெய்",
  "actions.cancel": "ரத்து செய்",
  "actions.done.approved": "ஒப்புக்கொள்ளப்பட்டது.",
  "actions.done.changes_requested": "மாற்றங்கள் கேட்கப்பட்டன.",
  "actions.done.withdrawn": "திரும்பப் பெறப்பட்டது.",
  "actions.withdraw_warning": "இந்தப் பதிப்பைத் திரும்பப் பெறவா? அதன் உள்ளடக்கம் நீக்கப்படும்.",
};
