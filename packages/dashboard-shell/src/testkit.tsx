import type { ReactNode } from "react";
import { signedIn, user } from "@menuly/auth-ui/testing";
import type { Reply } from "@menuly/auth-ui/testing";

// Test helpers for the shell: a session with the given kind, factor and capabilities.
// Values are placeholders.
export interface Membership {
  restaurant_id: string;
  display_name: string;
  role: string;
  capabilities: string[];
}

export const restA = "00000000-0000-0000-0000-0000000000a1";
export const restB = "00000000-0000-0000-0000-0000000000b2";

export function membership(rid: string, name: string, capabilities: string[]): Membership {
  return { restaurant_id: rid, display_name: name, role: "owner", capabilities };
}

export function sessionOf(options: {
  kind: "restaurant" | "internal";
  totpEnrolled?: boolean;
  memberships?: Membership[];
  internalCapabilities?: string[];
  uiLocale?: string;
}): Reply {
  return {
    body: {
      ...(signedIn.body as object),
      user: {
        ...user,
        kind: options.kind,
        full_name: "Test User",
        ui_locale: options.uiLocale ?? user.ui_locale,
      },
      totp_enrolled: options.totpEnrolled ?? false,
      memberships: options.memberships ?? [],
      internal_capabilities: options.internalCapabilities ?? [],
    },
  };
}

export function page(title: string): ReactNode {
  return <p>{title}</p>;
}
