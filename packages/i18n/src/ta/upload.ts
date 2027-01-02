import type { upload as english } from "../en/upload";

export const upload: Record<keyof typeof english, string> = {
  "upload.uploading": "பதிவேறுகிறது…",
  "upload.checking": "கோப்பு சரிபார்க்கப்படுகிறது…",
  "upload.still_checking": "கோப்பு இன்னும் சரிபார்க்கப்படுகிறது. சில நிமிடங்கள் ஆகலாம்.",
  "upload.try_again": "மீண்டும் முயல்",
  "upload.error.failed": "பதிவேற்றம் தோல்வியடைந்தது.",
  "upload.error.heic":
    "இந்தப் பட வடிவம் ஆதரிக்கப்படவில்லை. இதை உங்கள் iPhone-இலிருந்து பதிவேற்றவும், அல்லது முதலில் JPEG ஆகச் சேமிக்கவும்.",
  "upload.error.too_large": "கோப்பு 25 MB-ஐ விடப் பெரியது.",
  "upload.error.wrong_type": "JPEG, PNG அல்லது WebP படத்தைத் தேர்ந்தெடுக்கவும்.",
  "upload.error.too_many_pixels": "படம் மிகப் பெரியது. சிறியதைத் தேர்ந்தெடுக்கவும்.",
  "upload.error.unreadable": "கோப்பைப் படிக்க முடியவில்லை. வேறொன்றைத் தேர்ந்தெடுக்கவும்.",
  "upload.error.photo_limit":
    "இந்த உணவகம் 24 மணி நேரத்தில் 400 படங்கள் என்ற வரம்பை எட்டிவிட்டது. பின்னர் மீண்டும் முயலவும்.",
  "upload.error.menu_file_limit":
    "இந்த உணவகம் கடந்த 24 மணி நேரத்தில் 100 மெனு கோப்புகளைப் பதிவேற்றியுள்ளது. பிறகு மீண்டும் முயற்சிக்கவும்.",
  "upload.ready": "கோப்பு தயார்.",
  "upload.error.branding_upload_limit":
    "இந்த உணவகம் கடந்த 24 மணி நேரத்தில் 40 லோகோ மற்றும் முகப்புப் படங்களைப் பதிவேற்றியுள்ளது. பிறகு முயலவும்.",
};
