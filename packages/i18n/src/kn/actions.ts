import type { actions as english } from "../en/actions";

export const actions: Record<keyof typeof english, string> = {
  "actions.title": "ಪರಿಶೀಲನೆಯ ಕ್ರಿಯೆಗಳು",
  "actions.approve": "ಅನುಮೋದಿಸಿ",
  "actions.request_changes": "ಬದಲಾವಣೆ ಕೋರಿ",
  "actions.withdraw": "ಹಿಂಪಡೆಯಿರಿ",
  "actions.confirm": "ಖಚಿತಪಡಿಸಿ",
  "actions.cancel": "ರದ್ದುಮಾಡಿ",
  "actions.done.approved": "ಅನುಮೋದಿಸಲಾಗಿದೆ.",
  "actions.done.changes_requested": "ಬದಲಾವಣೆಗಳನ್ನು ಕೋರಲಾಗಿದೆ.",
  "actions.done.withdrawn": "ಹಿಂಪಡೆಯಲಾಗಿದೆ.",
  "actions.withdraw_warning": "ಈ ಆವೃತ್ತಿಯನ್ನು ಹಿಂಪಡೆಯಬೇಕೆ? ಅದರ ವಿಷಯವನ್ನು ತೆಗೆದುಹಾಕಲಾಗುತ್ತದೆ.",
};
