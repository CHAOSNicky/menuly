import { useParams } from "react-router";
import { CheckPage, PublishUpload, UploadPage } from "@menuly/menu-import";
import { useRestaurant } from "./RestaurantRoute";

// The Owner's or Manager's upload of their printed menu (D-202). The routes need
// `menu.import` (route table).
export function UploadRoute() {
  const { id } = useRestaurant();
  return <UploadPage api="restaurant" rid={id} base={`/r/${id}`} />;
}

export function CheckRoute() {
  const { id } = useRestaurant();
  const { mid = "" } = useParams();
  return <CheckPage api="restaurant" rid={id} mid={mid} base={`/r/${id}`} />;
}

export function PublishUploadRoute() {
  const restaurant = useRestaurant();
  const { mid = "" } = useParams();
  return (
    <PublishUpload
      key={`${restaurant.id}/${mid}`}
      rid={restaurant.id}
      mid={mid}
      base={`/r/${restaurant.id}`}
      publicUrl={restaurant.public_url}
    />
  );
}
