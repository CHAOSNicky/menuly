import { useEffect, useState } from "react";
import { useAuth } from "@menuly/auth-ui";
import type { EvidenceMember } from "@menuly/approvals";
import { menuApi } from "./menuApi";

// The restaurant's people for the evidence fields, read once when `enabled` (the Menuly team
// only; a restaurant user never records evidence).
export function useMembers(rid: string, enabled: boolean) {
  const { client } = useAuth();
  const [members, setMembers] = useState<EvidenceMember[] | "error" | null>(null);
  useEffect(() => {
    if (!enabled) return;
    let current = true;
    menuApi(client, "admin", rid)
      .listMembers()
      .then(
        (result) => {
          if (current) setMembers(result.ok && result.data ? result.data.members : "error");
        },
        () => {
          if (current) setMembers("error");
        },
      );
    return () => {
      current = false;
    };
  }, [client, rid, enabled]);
  return members;
}
