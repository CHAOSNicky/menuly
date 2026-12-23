import type { dietary as english } from "../en/dietary";

export const dietary: Record<keyof typeof english, string> = {
  "dietary.veg": "சைவம்",
  "dietary.non_veg": "அசைவம்",
  "dietary.egg": "முட்டை உள்ளது",
  "dietary.tick": "உணவு வகை மற்றும் ஒவ்வாமை விவரங்களைச் சரிபார்த்தேன், அவை சரி",
  "dietary.unconfirmed":
    "இந்த உணவு வகை மற்றும் ஒவ்வாமை விவரங்களை Menuly உள்ளிட்டது. உறுதி செய்யும் வரை வாடிக்கையாளர்களுக்கு “வழங்கப்படவில்லை” என்று தெரியும்.",
};
