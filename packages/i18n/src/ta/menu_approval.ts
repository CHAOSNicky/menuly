import type { menu_approval as english } from "../en/menu_approval";

export const menu_approval: Record<keyof typeof english, string> = {
  "menu_approval.title": "மெனுவை ஒப்புக்கொள்ளுங்கள்",
  "menu_approval.intro":
    "ஒவ்வொரு உணவு, விலை, படம், மொழிபெயர்ப்பையும் சரிபார்க்கவும். ஒப்புதல் முழு மெனுவுக்கும் பொருந்தும்.",
  "menu_approval.none": "உங்கள் ஒப்புதலுக்காக எந்த மெனுவும் காத்திருக்கவில்லை.",
  "menu_approval.load_failed": "மெனுவை ஏற்ற முடியவில்லை.",
  "menu_approval.details": "உணவு வகை மற்றும் ஒவ்வாமை விவரங்கள்",
  "menu_approval.tick": "இந்த விவரங்கள் சரி: {name}",
  "menu_approval.unconfirmed":
    "உணவு வகை, ஒவ்வாமை விவரங்கள் உறுதி செய்யப்படாத உணவுகளின் எண்ணிக்கை: {n}. பின்னர் உறுதி செய்யலாம்.",
  "menu_approval.approve": "மெனுவை ஒப்புக்கொள்",
  "menu_approval.changes": "மாற்றங்களைக் கேள்",
  "menu_approval.comment": "கருத்து: {name}",
  "menu_approval.add_comment": "கருத்தைச் சேர்: {name}",
  "menu_approval.comment_needed": "குறைந்தது ஓர் உணவு, படம் அல்லது மொழிபெயர்ப்பில் கருத்து எழுதவும்.",
  "menu_approval.correct": "நீங்களே திருத்துங்கள்: {name}",
  "menu_approval.approved": "மெனு ஒப்புக்கொள்ளப்பட்டது. இன்னும் நேரலையில் இல்லை.",
  "menu_approval.sent_back": "உங்கள் கருத்துகள் அனுப்பப்பட்டன. Menuly மெனுவைத் திருத்தி மீண்டும் அனுப்பும்.",
  "menu_approval.changed":
    "நீங்கள் பார்க்கும்போது மெனு மாறியது. மீண்டும் காட்டப்படுகிறது; மறுபடி சரிபார்க்கவும்.",
  "menu_approval.closed": "இந்த ஒப்புதல் இனி திறந்தில் இல்லை.",
  "menu_approval.price_on_request": "விலை கேட்டால் சொல்லப்படும்",
  "menu_approval.ingredients": "பொருட்கள்: {list}",
  "menu_approval.sold_out": "உணவு தீர்ந்தால்: {rule}",
  "menu_approval.offer": "சலுகை: {price}",
  "menu_approval.offer_from": "சலுகை தொடக்கம்: {date}",
  "menu_approval.offer_until": "சலுகை முடிவு: {date}",
  "menu_approval.add_photo_comment": "படத்துக்குக் கருத்தைச் சேர்: {name}",
  "menu_approval.photo_comment": "படம் குறித்த கருத்து: {name}",
  "menu_approval.photos_tick":
    "படங்கள் எங்கள் உணவுகளுடன் பொருந்துகின்றன, நாங்கள் அனுப்பிய படங்களைப் பயன்படுத்தலாம்.",
  "menu_approval.photos_tick_needed": "மெனுவை ஒப்புக்கொள்ள இதில் குறியிடவும்.",
  "menu_approval.error.draft_save_again":
    "அங்கீகரிக்கும் முன் ஓர் உணவை மீண்டும் சேமிக்க வேண்டும். மெனுவை மீண்டும் அனுப்ப Menuly குழுவிடம் கேளுங்கள்.",
  "menu_approval.error.menu_empty":
    "மெனுவில் எந்த உணவும் தெரியாது, எனவே அங்கீகரிக்க முடியாது. மறைக்கப்பட்ட உணவையோ பிரிவையோ காட்டவும், அல்லது ஓர் உணவை உள்ளது எனக் குறிக்கவும்.",
  "menu_approval.branding": "பெயர், லோகோ மற்றும் தோற்றம்",
  "menu_approval.slogan": "முழக்கம்: {text}",
  "menu_approval.design": "வடிவமைப்பு: {name}",
  "menu_approval.main_colour": "முதன்மை நிறம்: {colour}",
  "menu_approval.accent_colour": "இரண்டாம் நிறம்: {colour}",
  "menu_approval.default_colour": "வடிவமைப்பின் சொந்த நிறம்",
  "menu_approval.effects_on": "அசையும் விளைவுகள் இயக்கத்தில் உள்ளன",
  "menu_approval.effects_off": "அசையும் விளைவுகள் அணைக்கப்பட்டுள்ளன",
  "menu_approval.google": "Google மதிப்பீடு: {rating}, கருத்துகள்: {count}",
  "menu_approval.logo_alt": "லோகோ: {name}",
  "menu_approval.cover_alt": "அட்டைப்படம்: {name}",
  "menu_approval.pictures_tick":
    "இந்தப் படங்களைப் பயன்படுத்த எங்களுக்கு உரிமை உண்டு. அட்டைப்படம் எங்கள் சொந்த உணவு அல்லது இடத்தைக் காட்டுகிறது.",
  "menu_approval.photos_and_pictures_tick":
    "புகைப்படங்கள் எங்கள் உணவுகளுடன் பொருந்துகின்றன, லோகோவையும் அட்டைப்படத்தையும் பயன்படுத்த எங்களுக்கு உரிமை உண்டு, அட்டைப்படம் எங்கள் சொந்த உணவு அல்லது இடத்தைக் காட்டுகிறது.",
};
