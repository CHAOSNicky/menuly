import { useCallback } from "react";
import { Link } from "react-router";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import { namingRequest, useChangeRequest } from "@menuly/menu-editor";
import { OrderingSettings, Tables } from "@menuly/ordering";
import { outcome } from "@menuly/dashboard-shell";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";

// A restaurant's tables and ordering settings for the team (D-121, D-122). After onboarding
// a change names the restaurant's recorded request, and the cancel setting is the Owner's
// alone (D-144, D-126).
export function OrderingSection({ rid, canSetRule }: { rid: string; canSetRule: boolean }) {
  const t = useT();
  const { client } = useAuth();
  const fetcher = useCallback(
    async () =>
      outcome(await client.GET("/api/admin/restaurants/{rid}/menu", { params: { path: { rid } } })),
    [client, rid],
  );
  const { state, retry } = useLoad(fetcher);
  const onboarding = state.status === "ready" ? state.data.onboarding : undefined;
  const request = useChangeRequest("admin", rid, onboarding);
  const named = request.requestId ? namingRequest(client, request.requestId) : client;
  const locked = onboarding === undefined || request.locked;
  if (state.status === "error") {
    return <LoadError message="tables.settings_failed" onRetry={retry} />;
  }
  return (
    <>
      {request.bar}
      <Tables rid={rid} api="admin" client={named} locked={locked} />
      <OrderingSettings
        rid={rid}
        api="admin"
        client={named}
        locked={locked}
        canSetCancelRule={canSetRule && onboarding !== "ended"}
        taxLink={<Link to={`/restaurants/${rid}/menu/settings`}>{t("menu.link.settings")}</Link>}
      />
    </>
  );
}
