import { BrandingPage, PreviewPage } from "@menuly/branding";
import { useRestaurant } from "./RestaurantRoute";

// The Branding page needs `branding.approve`, the preview `dashboard.view` (route table).
export function BrandingRoute() {
  return <BrandingPage rid={useRestaurant().id} api="restaurant" />;
}

export function PreviewRoute() {
  return <PreviewPage rid={useRestaurant().id} api="restaurant" />;
}
