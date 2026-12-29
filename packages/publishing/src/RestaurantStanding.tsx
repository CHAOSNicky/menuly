import { useCallback } from "react";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import { LoadFailed } from "./LoadFailed";
import { PauseSection } from "./PauseSection";
import { teamApi } from "./publishingApi";
import { SubscriptionSection } from "./SubscriptionSection";
import { useRead } from "./useRead";

// The team's view of one restaurant's pause and subscription, read once for both. Reading
// needs `billing.records.view`; each action has its own capability.
export function RestaurantStanding({
  rid,
  name,
  test,
  churned,
  capabilities,
  onChanged,
}: {
  rid: string;
  name: string;
  test: boolean;
  churned: boolean;
  capabilities: readonly string[];
  onChanged: () => void;
}) {
  const t = useT();
  const { client } = useAuth();
  const read = useCallback(() => teamApi(client, rid).subscription(), [client, rid]);
  const { value, reload, retry } = useRead(read);
  if (value.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (value.status === "error") {
    return <LoadFailed message="publishing.standing.load_failed" onRetry={retry} />;
  }
  const changed = () => {
    reload();
    onChanged();
  };
  return (
    <>
      {churned ? null : (
        <PauseSection
          rid={rid}
          subscription={value.data}
          mayPause={capabilities.includes("menu.pause")}
          mayResume={capabilities.includes("menu.reactivate")}
          onChanged={changed}
        />
      )}
      <SubscriptionSection
        rid={rid}
        name={name}
        test={test}
        churned={churned}
        subscription={value.data}
        mayManage={capabilities.includes("billing.records.manage")}
        onChanged={changed}
      />
    </>
  );
}
