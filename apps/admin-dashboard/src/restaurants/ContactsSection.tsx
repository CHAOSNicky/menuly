import { useCallback } from "react";
import { useAuth } from "@menuly/auth-ui";
import { useT } from "@menuly/i18n";
import { ContactsForm, outcome } from "@menuly/dashboard-shell";
import { namingRequest, useChangeRequest } from "@menuly/menu-editor";
import { LoadError } from "../LoadError";
import { useLoad } from "../useLoad";

// A restaurant's contact details for the team. A diner reads and orders by them, so after
// onboarding the team's save names the restaurant's recorded request (D-144).
export function ContactsSection({ rid, canEdit }: { rid: string; canEdit: boolean }) {
  const t = useT();
  return (
    <section aria-labelledby="contacts-heading">
      <h2 id="contacts-heading">{t("contacts.title")}</h2>
      {canEdit ? (
        <TeamContacts rid={rid} />
      ) : (
        <ContactsForm rid={rid} api="admin" canEdit={false} />
      )}
    </section>
  );
}

function TeamContacts({ rid }: { rid: string }) {
  const t = useT();
  const { client } = useAuth();
  // Where the restaurant's onboarding stands is said by its menu.
  const fetcher = useCallback(
    async () =>
      outcome(await client.GET("/api/admin/restaurants/{rid}/menu", { params: { path: { rid } } })),
    [client, rid],
  );
  const { state, retry } = useLoad(fetcher);
  const onboarding = state.status === "ready" ? state.data.onboarding : undefined;
  const request = useChangeRequest("admin", rid, onboarding);
  if (state.status === "error") {
    return <LoadError message="contacts.load_failed" onRetry={retry} />;
  }
  // The form waits for it: a Save that unlocked in front of the reader would fade in.
  if (onboarding === undefined) return <p role="status">{t("common.loading")}</p>;
  return (
    <>
      {request.bar}
      <ContactsForm
        rid={rid}
        api="admin"
        canEdit
        saveWith={request.requestId ? namingRequest(client, request.requestId) : client}
        locked={request.locked}
      />
    </>
  );
}
