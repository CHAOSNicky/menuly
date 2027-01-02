import type { upload as english } from "../en/upload";

export const upload: Record<keyof typeof english, string> = {
  "upload.uploading": "अपलोड हो रहा है…",
  "upload.checking": "फ़ाइल जाँची जा रही है…",
  "upload.still_checking": "फ़ाइल की जाँच अभी चल रही है। कुछ मिनट लग सकते हैं।",
  "upload.try_again": "फिर कोशिश करें",
  "upload.error.failed": "अपलोड नहीं हो सका।",
  "upload.error.heic":
    "यह फ़ोटो फ़ॉर्मैट समर्थित नहीं है। इसे अपने iPhone से अपलोड करें, या पहले JPEG के रूप में सहेजें।",
  "upload.error.too_large": "फ़ाइल 25 MB से बड़ी है।",
  "upload.error.wrong_type": "JPEG, PNG या WebP तस्वीर चुनें।",
  "upload.error.too_many_pixels": "तस्वीर बहुत बड़ी है। छोटी तस्वीर चुनें।",
  "upload.error.unreadable": "फ़ाइल पढ़ी नहीं जा सकी। दूसरी फ़ाइल चुनें।",
  "upload.error.photo_limit": "यह रेस्तराँ 24 घंटे में 400 फ़ोटो की सीमा तक पहुँच गया है। बाद में फिर कोशिश करें।",
  "upload.error.menu_file_limit":
    "इस रेस्तराँ ने पिछले 24 घंटों में 100 मेनू फ़ाइलें अपलोड की हैं। बाद में फिर कोशिश करें।",
  "upload.ready": "फ़ाइल तैयार है।",
  "upload.error.branding_upload_limit":
    "इस रेस्तराँ ने पिछले 24 घंटों में 40 लोगो और कवर तस्वीरें अपलोड की हैं। बाद में फिर कोशिश करें।",
};
