// Hindi texts of the menu reader (D-139), until Four languages adds hi.ts.
import type { en } from "./en";

export const hiMenuImport: Record<Extract<keyof typeof en, `menuImport.${string}`>, string> = {
  "menuImport.error.heic_not_supported":
    "यह फ़ोटो फ़ॉर्मैट समर्थित नहीं है। इसे अपने iPhone से अपलोड करें, या पहले इसे JPEG या PDF के रूप में सेव करें।",
};
