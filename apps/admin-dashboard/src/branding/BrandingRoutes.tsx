import { Link, useParams } from "react-router";
import { BrandingPage, PreviewPage } from "@menuly/branding";
import { useT } from "@menuly/i18n";

// The team's Branding and preview pages of one restaurant; the route table names the
// capability of each.
function Page({ preview = false }: { preview?: boolean }) {
  const t = useT();
  const { rid = "" } = useParams();
  const Screen = preview ? PreviewPage : BrandingPage;
  return (
    <>
      <p>
        <Link to={`/restaurants/${rid}`}>{t("admin.detail.back_to_restaurant")}</Link>
      </p>
      <Screen key={rid} rid={rid} api="admin" />
    </>
  );
}

export const AdminBrandingRoute = () => <Page />;
export const AdminPreviewRoute = () => <Page preview />;
