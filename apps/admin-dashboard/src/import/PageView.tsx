import { useState } from "react";
import { useT } from "@menuly/i18n";
import type { ImportPage } from "./importApi";

const ZOOMS = [1, 1.5, 2, 3];
const percent = (part: number) => `${Math.round(part * 1000) / 10}%`;

// One page picture with the chosen row's place marked on it.
export function PageView({
  pages,
  seq,
  box,
  onPage,
}: {
  pages: ImportPage[];
  seq: number;
  box: number[] | null;
  onPage: (seq: number) => void;
}) {
  const t = useT();
  const [zoom, setZoom] = useState(0);
  const index = Math.max(
    0,
    pages.findIndex((p) => p.seq === seq),
  );
  const page = pages[index];
  if (!page) return null;
  const [left = 0, top = 0, right = 0, bottom = 0] = box ?? [];
  const vars = { page: String(index + 1), pages: String(pages.length) };
  return (
    <div className="import-page">
      <div className="import-tools">
        <span>{t("menuImport.page_of", vars)}</span>
        <button
          type="button"
          disabled={index === 0}
          onClick={() => onPage(pages[index - 1]?.seq ?? seq)}
        >
          {t("menuImport.prev")}
        </button>
        <button
          type="button"
          disabled={index === pages.length - 1}
          onClick={() => onPage(pages[index + 1]?.seq ?? seq)}
        >
          {t("menuImport.next")}
        </button>
        <button type="button" disabled={zoom === 0} onClick={() => setZoom(zoom - 1)}>
          {t("menuImport.zoom_out")}
        </button>
        <button
          type="button"
          disabled={zoom === ZOOMS.length - 1}
          onClick={() => setZoom(zoom + 1)}
        >
          {t("menuImport.zoom_in")}
        </button>
      </div>
      <div className="import-scroll" tabIndex={0}>
        <div className="import-picture" style={{ width: percent(ZOOMS[zoom] ?? 1) }}>
          <Picture key={page.seq} url={page.url} alt={t("menuImport.picture", vars)} />
          {box ? (
            <div
              data-testid="mark"
              className="import-mark"
              style={{
                left: percent(left),
                top: percent(top),
                width: percent(right - left),
                height: percent(bottom - top),
              }}
            />
          ) : null}
        </div>
      </div>
    </div>
  );
}

// Every read of the upload signs a new link. The first one is kept, so the picture is not
// fetched again after each save; the latest is used when the first has expired.
function Picture({ url, alt }: { url: string; alt: string }) {
  const [src, setSrc] = useState(url);
  return <img src={src} alt={alt} onError={() => setSrc(url)} />;
}
