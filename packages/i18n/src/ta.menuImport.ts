// Tamil texts of the menu reader (D-139), until Four languages adds ta.ts.
import type { en } from "./en";

export const taMenuImport: Record<Extract<keyof typeof en, `menuImport.${string}`>, string> = {
  "menuImport.error.heic_not_supported":
    "இந்தப் புகைப்பட வடிவம் ஆதரிக்கப்படவில்லை. இதை உங்கள் iPhone-இலிருந்து பதிவேற்றுங்கள், அல்லது முதலில் JPEG அல்லது PDF ஆகச் சேமியுங்கள்.",
};
