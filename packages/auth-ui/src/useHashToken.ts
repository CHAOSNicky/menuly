import { useEffect, useState } from "react";

function readToken(): string {
  return new URLSearchParams(window.location.hash.replace(/^#/, "")).get("token") ?? "";
}

// The token of an emailed link is in the URL fragment, never a query (doc 06 T5).
// It is read once and removed from the address bar before any request is sent.
export function useHashToken(): string {
  const [token] = useState(readToken);
  useEffect(() => {
    if (window.location.hash !== "") {
      window.history.replaceState(
        window.history.state,
        "",
        window.location.pathname + window.location.search,
      );
    }
  }, []);
  return token;
}
