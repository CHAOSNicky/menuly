// Hindi UI strings, written by Claude (D-139), one file per area in hi/.
import type { en } from "./en";
import { language } from "./hi/language";
import { common } from "./hi/common";
import { auth } from "./hi/auth";
import { home } from "./hi/home";
import { shell } from "./hi/shell";
import { members } from "./hi/members";
import { restaurant } from "./hi/restaurant";
import { contacts } from "./hi/contacts";
import { admin } from "./hi/admin";
import { translation } from "./hi/translation";
import { vocabulary } from "./hi/vocabulary";
import { languages } from "./hi/languages";
import { menu } from "./hi/menu";
import { item } from "./hi/item";
import { dietary } from "./hi/dietary";
import { allergen } from "./hi/allergen";
import { prices } from "./hi/prices";
import { label } from "./hi/label";
import { quick } from "./hi/quick";
import { rule } from "./hi/rule";
import { settings } from "./hi/settings";
import { offers } from "./hi/offers";
import { view } from "./hi/view";
import { branding } from "./hi/branding";
import { actions } from "./hi/actions";
import { evidence } from "./hi/evidence";
import { reviews } from "./hi/reviews";
import { review } from "./hi/review";
import { notices } from "./hi/notices";
import { role_switches } from "./hi/role_switches";
import { send_menu } from "./hi/send_menu";
import { menu_approval } from "./hi/menu_approval";
import { change_request } from "./hi/change_request";
import { save } from "./hi/save";
import { menuImport } from "./hi/menuImport";
import { ordering } from "./hi/ordering";
import { kitchen } from "./hi/kitchen";
import { tables } from "./hi/tables";
import { qr } from "./hi/qr";
import { photo } from "./hi/photo";
import { upload } from "./hi/upload";
import { publishing } from "./hi/publishing";

export const hi: Record<keyof typeof en, string> = {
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
