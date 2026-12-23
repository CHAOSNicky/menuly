import type { languages as english } from "../en/languages";

export const languages: Record<keyof typeof english, string> = {
  "languages.title": "भाषाएँ",
  "languages.load_failed": "भाषाएँ लोड नहीं हो सकीं।",
  "languages.empty": "कोई भाषा नहीं है।",
  "languages.count.nothing": "अनुवाद के लिए अभी कुछ नहीं है।",
  "languages.count.approved": "{total} में से {n} मंज़ूर",
  "languages.count.waiting": "{n} मंज़ूरी के इंतज़ार में",
  "languages.count.outdated": "{n} फिर मंज़ूर करने हैं",
  "languages.count.missing": "{n} का अनुवाद नहीं हुआ",
  "languages.open": "अनुवाद खोलें: {language}",
  "languages.pick": "मेनू में दिखने वाली भाषाएँ",
  "languages.english": "अंग्रेज़ी (हमेशा चालू)",
  "languages.save": "भाषाएँ सहेजें",
  "languages.saved": "सहेज लिया गया।",
  "languages.conflict": "किसी और ने भाषाएँ बदलीं। मौजूदा चयन दिखाया गया है।",
  "languages.not_picked": "मेनू में यह भाषा नहीं दिखती।",
};
