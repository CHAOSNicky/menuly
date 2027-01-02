// Kannada UI strings, written by Claude (D-139), one file per area in kn/.
// A placeholder stands alone, never followed by a case suffix, because the suffix
// depends on the word filled in.
import type { en } from "./en";
import { language } from "./kn/language";
import { common } from "./kn/common";
import { auth } from "./kn/auth";
import { home } from "./kn/home";
import { shell } from "./kn/shell";
import { members } from "./kn/members";
import { restaurant } from "./kn/restaurant";
import { contacts } from "./kn/contacts";
import { admin } from "./kn/admin";
import { translation } from "./kn/translation";
import { vocabulary } from "./kn/vocabulary";
import { languages } from "./kn/languages";
import { menu } from "./kn/menu";
import { item } from "./kn/item";
import { dietary } from "./kn/dietary";
import { allergen } from "./kn/allergen";
import { prices } from "./kn/prices";
import { label } from "./kn/label";
import { quick } from "./kn/quick";
import { rule } from "./kn/rule";
import { settings } from "./kn/settings";
import { offers } from "./kn/offers";
import { view } from "./kn/view";
import { branding } from "./kn/branding";
import { actions } from "./kn/actions";
import { evidence } from "./kn/evidence";
import { reviews } from "./kn/reviews";
import { review } from "./kn/review";
import { notices } from "./kn/notices";
import { role_switches } from "./kn/role_switches";
import { send_menu } from "./kn/send_menu";
import { menu_approval } from "./kn/menu_approval";
import { change_request } from "./kn/change_request";
import { save } from "./kn/save";
import { menuImport } from "./kn/menuImport";
import { ordering } from "./kn/ordering";
import { kitchen } from "./kn/kitchen";
import { tables } from "./kn/tables";
import { qr } from "./kn/qr";
import { photo } from "./kn/photo";
import { upload } from "./kn/upload";
import { publishing } from "./kn/publishing";

export const kn: Record<keyof typeof en, string> = {
  ...language,
  ...common,
  ...auth,
  ...home,
  ...shell,
  ...members,
  ...restaurant,
  ...contacts,
  ...admin,
  ...translation,
  ...vocabulary,
  ...languages,
  ...menu,
  ...item,
  ...dietary,
  ...allergen,
  ...prices,
  ...label,
  ...quick,
  ...rule,
  ...settings,
  ...offers,
  ...view,
  ...branding,
  ...actions,
  ...evidence,
  ...reviews,
  ...review,
  ...notices,
  ...role_switches,
  ...send_menu,
  ...menu_approval,
  ...change_request,
  ...save,
  ...menuImport,
  ...ordering,
  ...kitchen,
  ...tables,
  ...qr,
  ...photo,
  ...upload,
  ...publishing,
};
