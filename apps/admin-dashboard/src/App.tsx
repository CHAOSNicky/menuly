import { AuthGate } from "@menuly/auth-ui";
import { createClient } from "@menuly/api-client";
import type { ApiClient } from "@menuly/api-client";
import { Home } from "./Home";

const defaultClient = createClient();

export function App({ client = defaultClient }: { client?: ApiClient }) {
  return (
    <AuthGate app="admin" client={client}>
      <Home />
    </AuthGate>
  );
}
