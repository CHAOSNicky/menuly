// Tamil UI strings, written by Claude (D-139), one file per area in ta/.
import type { en } from "./en";
import { language } from "./ta/language";
import { common } from "./ta/common";
import { auth } from "./ta/auth";
import { home } from "./ta/home";
import { shell } from "./ta/shell";
import { members } from "./ta/members";
import { restaurant } from "./ta/restaurant";
import { contacts } from "./ta/contacts";
import { admin } from "./ta/admin";
import { translation } from "./ta/translation";
import { vocabulary } from "./ta/vocabulary";
import { languages } from "./ta/languages";
import { menu } from "./ta/menu";
import { item } from "./ta/item";
import { dietary } from "./ta/dietary";
import { allergen } from "./ta/allergen";
import { prices } from "./ta/prices";
import { label } from "./ta/label";
import { quick } from "./ta/quick";
import { rule } from "./ta/rule";
import { settings } from "./ta/settings";
import { offers } from "./ta/offers";
import { view } from "./ta/view";
import { branding } from "./ta/branding";
import { actions } from "./ta/actions";
import { evidence } from "./ta/evidence";
import { reviews } from "./ta/reviews";
import { review } from "./ta/review";
import { notices } from "./ta/notices";
import { role_switches } from "./ta/role_switches";
import { send_menu } from "./ta/send_menu";
import { menu_approval } from "./ta/menu_approval";
import { change_request } from "./ta/change_request";
import { save } from "./ta/save";
import { menuImport } from "./ta/menuImport";
import { ordering } from "./ta/ordering";
import { kitchen } from "./ta/kitchen";
import { tables } from "./ta/tables";
import { qr } from "./ta/qr";
import { photo } from "./ta/photo";
import { upload } from "./ta/upload";
import { publishing } from "./ta/publishing";

export const ta: Record<keyof typeof en, string> = {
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
