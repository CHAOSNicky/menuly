import type { Locale } from "@menuly/menu-render";

// The words of the public page around the menu; the menu's own are in menu-render.
const en = {
  loading: "Loading the menu…",
  paused: "This menu is not available right now.",
  askStaff: "Please ask the staff for the menu.",
  notFound: "There is no menu at this address.",
  failed: "The menu did not load.",
  tryAgain: "Try again",
};

export const strings: Record<Locale, Record<keyof typeof en, string>> = {
  en,
  kn: {
    loading: "ಮೆನು ಲೋಡ್ ಆಗುತ್ತಿದೆ…",
    paused: "ಈ ಮೆನು ಸದ್ಯಕ್ಕೆ ಲಭ್ಯವಿಲ್ಲ.",
    askStaff: "ಮೆನುಗಾಗಿ ದಯವಿಟ್ಟು ಸಿಬ್ಬಂದಿಯನ್ನು ಕೇಳಿ.",
    notFound: "ಈ ವಿಳಾಸದಲ್ಲಿ ಯಾವುದೇ ಮೆನು ಇಲ್ಲ.",
    failed: "ಮೆನು ಲೋಡ್ ಆಗಲಿಲ್ಲ.",
    tryAgain: "ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ",
  },
  hi: {
    loading: "मेनू लोड हो रहा है…",
    paused: "यह मेनू अभी उपलब्ध नहीं है।",
    askStaff: "मेनू के लिए कृपया कर्मचारियों से पूछें।",
    notFound: "इस पते पर कोई मेनू नहीं है।",
    failed: "मेनू लोड नहीं हुआ।",
    tryAgain: "फिर से कोशिश करें",
  },
  ta: {
    loading: "மெனு ஏற்றப்படுகிறது…",
    paused: "இந்த மெனு தற்போது கிடைக்கவில்லை.",
    askStaff: "மெனுவுக்குப் பணியாளர்களிடம் கேட்கவும்.",
    notFound: "இந்த முகவரியில் மெனு எதுவும் இல்லை.",
    failed: "மெனு ஏற்றப்படவில்லை.",
    tryAgain: "மீண்டும் முயற்சிக்கவும்",
  },
};
