import type { actions as english } from "../en/actions";

export const actions: Record<keyof typeof english, string> = {
  "actions.title": "जाँच की कार्रवाई",
  "actions.approve": "मंज़ूर करें",
  "actions.request_changes": "बदलाव माँगें",
  "actions.withdraw": "वापस लें",
  "actions.confirm": "पुष्टि करें",
  "actions.cancel": "रद्द करें",
  "actions.done.approved": "मंज़ूर हो गया।",
  "actions.done.changes_requested": "बदलाव माँगे गए।",
  "actions.done.withdrawn": "वापस ले लिया गया।",
  "actions.withdraw_warning": "यह संस्करण वापस लें? इसकी सामग्री हटा दी जाती है।",
};
