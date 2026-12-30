// English UI strings, one file per area in en/: a key's area is its part before
// the first dot. Keys are the contract: kn/, hi/ and ta/ must define every key
// (D-139).
// Placeholders are written {name} and filled by useT's second argument.
import { language } from "./en/language";
import { common } from "./en/common";
import { auth } from "./en/auth";
import { home } from "./en/home";
import { shell } from "./en/shell";
import { members } from "./en/members";
import { restaurant } from "./en/restaurant";
import { contacts } from "./en/contacts";
import { admin } from "./en/admin";
import { translation } from "./en/translation";
import { vocabulary } from "./en/vocabulary";
import { languages } from "./en/languages";
import { menu } from "./en/menu";
import { item } from "./en/item";
import { dietary } from "./en/dietary";
import { allergen } from "./en/allergen";
import { prices } from "./en/prices";
import { label } from "./en/label";
import { quick } from "./en/quick";
import { rule } from "./en/rule";
import { settings } from "./en/settings";
import { offers } from "./en/offers";
import { view } from "./en/view";
import { branding } from "./en/branding";
import { actions } from "./en/actions";
import { evidence } from "./en/evidence";
import { reviews } from "./en/reviews";
import { review } from "./en/review";
import { notices } from "./en/notices";
import { role_switches } from "./en/role_switches";
import { send_menu } from "./en/send_menu";
import { menu_approval } from "./en/menu_approval";
import { change_request } from "./en/change_request";
import { save } from "./en/save";
import { menuImport } from "./en/menuImport";
import { ordering } from "./en/ordering";
import { kitchen } from "./en/kitchen";
import { tables } from "./en/tables";
import { qr } from "./en/qr";
import { photo } from "./en/photo";
import { upload } from "./en/upload";
import { publishing } from "./en/publishing";

export const en = {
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
