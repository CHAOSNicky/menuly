import { useCallback } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { outcome } from "@menuly/dashboard-shell";
import { useT } from "@menuly/i18n";
import { LoadFailed } from "./LoadFailed";
import { useRead } from "./useRead";

// The restaurant's printed code (D-03): the image, what it holds and the two files.
export function QrCode({
  api,
  rid,
  live,
  menuUrl,
  tablesPath,
}: {
  api: "restaurant" | "admin";
  rid: string;
  live: boolean;
  menuUrl: string;
  tablesPath?: string;
}) {
  const t = useT();
  const { client } = useAuth();
  const admin = api === "admin";
  const read = useCallback(async () => {
    const params = { params: { path: { rid } } };
    return outcome(
      admin
        ? await client.GET("/api/admin/restaurants/{rid}/qr", params)
        : await client.GET("/api/restaurants/{rid}/qr", params),
    );
  }, [client, admin, rid]);
  const { value, retry } = useRead(read);
  if (value.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (value.status === "error") return <LoadFailed message="qr.load_failed" onRetry={retry} />;
  const image = `/api/${admin ? "admin/" : ""}restaurants/${rid}/qr/image`;
  return (
    <>
      <img className="publishing-qr" src={`${image}?format=svg`} alt={t("qr.alt")} />
      <p>{t("qr.hint")}</p>
      <p className="publishing-qr-link">{value.data.url}</p>
      <p className="publishing-actions">
        <a href={`${image}?format=png&download=1`} download>
          {t("qr.download_png")}
        </a>
        <a href={`${image}?format=svg&download=1`} download>
          {t("qr.download_svg")}
        </a>
      </p>
      {live ? (
        <p>
          <a href={menuUrl}>{t("qr.open")}</a>
        </p>
      ) : (
        <p>{t("qr.not_live")}</p>
      )}
      {tablesPath ? (
        <p>
          {t("qr.tables")} <Link to={tablesPath}>{t("qr.tables_link")}</Link>
        </p>
      ) : null}
    </>
  );
}
