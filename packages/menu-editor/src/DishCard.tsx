import { Link } from "react-router";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { PhotoPicture } from "./PhotoPicture";
import { PriceLine } from "./PriceLine";
import { StateBadge } from "./StateBadge";
import type { MenuApiKind, MenuItem } from "./menuApi";
import type { useCan } from "./access";

// One dish of the Menu page. The diet and the description are those of the open version,
// else of the approved one; a role that does not edit drafts reads neither.
export function DishCard({
  rid,
  api,
  item,
  category,
  first,
  last,
  busy,
  locked,
  can,
  itemPath,
  onMove,
  onAvailability,
}: {
  rid: string;
  api: MenuApiKind;
  item: MenuItem;
  category: string;
  first: boolean;
  last: boolean;
  busy: boolean;
  locked: boolean;
  can: ReturnType<typeof useCan>;
  itemPath: (iid: string) => string;
  onMove: (by: -1 | 1) => void;
  onAvailability: (next: "available" | "unavailable") => void;
}) {
  const t = useT();
  const name = item.name || t("menu.item.untitled");
  const vars = { name };
  const content = item.draft?.content ?? item.approved?.content;
  const diet = content?.dietary_class;
  const off = item.availability === "unavailable";
  return (
    <li className={off ? "menu-card menu-card-off" : "menu-card"}>
      <div className="menu-card-picture">
        {item.photo ? (
          <PhotoPicture api={api} rid={rid} versionId={item.photo.id} dish={name} thumb />
        ) : (
          <span className="menu-card-blank" aria-hidden="true" />
        )}
        <span className="menu-card-category">{category}</span>
      </div>
      <div className="menu-card-body">
        <p className="menu-card-name">
          {diet ? (
            <span className={`menu-diet menu-diet-${diet}`}>
              <span aria-hidden="true" />
              <span className="menu-sr">{t(`dietary.${diet}` as MessageKey)}</span>
            </span>
          ) : null}
          {can("draft") ? <Link to={itemPath(item.id)}>{name}</Link> : <span>{name}</span>}
        </p>
        {content?.description_en ? (
          <p className="menu-card-text">{content.description_en}</p>
        ) : null}
        <p className="menu-card-price">
          <PriceLine item={item} />
        </p>
        <div className="menu-card-badges">
          {item.visibility === "hidden" ? (
            <span className="menu-badge">{t("menu.item.hidden")}</span>
          ) : null}
          <StateBadge item={item} />
          {off && !can("availability") ? (
            <span className="menu-badge">{t("menu.item.unavailable")}</span>
          ) : null}
        </div>
        {can("availability") ? (
          <label className="menu-switch">
            <input
              type="checkbox"
              role="switch"
              aria-label={t("quick.available_for", vars)}
              checked={!off}
              disabled={busy || locked}
              onChange={() => onAvailability(off ? "available" : "unavailable")}
            />
            <span aria-hidden="true">{t(off ? "menu.item.unavailable" : "quick.available")}</span>
          </label>
        ) : null}
        {can("structure") ? (
          <div className="menu-actions">
            <button
              type="button"
              className="auth-link-button"
              disabled={busy || locked || first}
              aria-label={t("menu.category.move_up", vars)}
              onClick={() => onMove(-1)}
            >
              {t("menu.short.up")}
            </button>
            <button
              type="button"
              className="auth-link-button"
              disabled={busy || locked || last}
              aria-label={t("menu.category.move_down", vars)}
              onClick={() => onMove(1)}
            >
              {t("menu.short.down")}
            </button>
          </div>
        ) : null}
      </div>
    </li>
  );
}
