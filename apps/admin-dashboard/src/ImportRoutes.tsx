import { useParams } from "react-router";
import { CheckPage, UploadPage } from "@menuly/menu-import";

// The upload of a restaurant's printed menu, by the team (D-137).
export function AdminUploadRoute() {
  const { rid = "" } = useParams();
  return <UploadPage api="admin" rid={rid} base={`/restaurants/${rid}`} />;
}

export function AdminCheckRoute() {
  const { rid = "", mid = "" } = useParams();
  return <CheckPage api="admin" rid={rid} mid={mid} base={`/restaurants/${rid}`} />;
}
