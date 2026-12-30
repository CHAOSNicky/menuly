import type { send_menu as english } from "../en/send_menu";

export const send_menu: Record<keyof typeof english, string> = {
  "send_menu.title": "மெனு ஒப்புதல்",
  "send_menu.send": "ஒப்புதலுக்கு மெனுவை அனுப்பு",
  "send_menu.sent": "உரிமையாளர், மேலாளர்களுக்கு அனுப்பப்பட்டது.",
  "send_menu.unchecked": "சரிபார்க்கப்படாததால் விடப்பட்ட மொழிபெயர்ப்புகளின் எண்ணிக்கை: {n}.",
  "send_menu.waiting": "மெனு உணவகத்தின் ஒப்புதலுக்காகக் காத்திருக்கிறது.",
  "send_menu.ended": "உணவகம் தன் மெனுவை ஒப்புக்கொண்டது.",
  "send_menu.cancel": "கோரிக்கையை ரத்து செய்",
  "send_menu.cancel_confirm": "ரத்து செய்யவா? உணவகம் இனி இந்த மெனுவை ஒப்புக்கொள்ள முடியாது.",
  "send_menu.cancel_yes": "ஆம், ரத்து செய்",
  "send_menu.keep": "வைத்திரு",
  "send_menu.person": "பொறுப்பாளர்",
  "send_menu.change_person": "நபரை மாற்று",
  "send_menu.saved": "சேமிக்கப்பட்டது.",
  "send_menu.error.changes_open": "ஓர் உணவில் கருத்து நிலுவையில் உள்ளது. முதலில் திருத்தவும்.",
  "send_menu.error.menu_empty":
    "மெனுவில் எந்த உணவும் தெரியாது: ஓர் உணவைச் சேர்க்கவும், அல்லது மறைக்கப்பட்ட அல்லது கிடைக்காத உணவைக் காட்டவும்.",
  "send_menu.error.stale": "இது இடையில் மாறியது. சமீபத்தியது காட்டப்படுகிறது.",
  "send_menu.pick_languages": "இந்த மொழி மெனுவுக்கு இன்னும் தேர்ந்தெடுக்கப்படவில்லை.",
  "send_menu.pick_link": "மொழிகளைத் தேர்ந்தெடு",
  "send_menu.error.draft_save_again":
    "முதலில் ஓர் உணவை மீண்டும் சேமிக்க வேண்டும். சமீபத்தில் மாற்றிய உணவுகளைத் திறந்து, சேமி என்பதை அழுத்தி, பின்னர் அனுப்பவும்.",
};
