import { useParams } from "react-router";
import { ReviewList, ReviewScreen } from "@menuly/approvals";
import { useT } from "@menuly/i18n";
import { useRestaurant } from "./RestaurantRoute";

// The review requests the Menuly team sent to the restaurant (T8). The routes need
// `content.approve` (route table).
export function ReviewsRoute() {
  const t = useT();
  const restaurant = useRestaurant();
  return (
    <>
      <h1>{t("reviews.title")}</h1>
      <ReviewList
        api="restaurant"
        rid={restaurant.id}
        reviewPath={(id) => `/r/${restaurant.id}/reviews/${id}`}
      />
    </>
  );
}

export function ReviewRoute() {
  const restaurant = useRestaurant();
  const { id } = useParams();
  return (
    <ReviewScreen
      key={id}
      api="restaurant"
      rid={restaurant.id}
      id={id ?? ""}
      backTo={`/r/${restaurant.id}/reviews`}
    />
  );
}
