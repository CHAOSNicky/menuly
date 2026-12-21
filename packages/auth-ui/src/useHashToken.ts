import { useLayoutEffect, useState } from "react";

function readToken(): string {
  return new URLSearchParams(window.location.hash.replace(/^#/, "")).get("token") ?? "";
}

function clearHash() {
  if (window.location.hash !== "") {
    window.history.replaceState(
      window.history.state,
      "",
      window.location.pathname + window.location.search,
    );
  }
}

// The token of an emailed link is in the URL fragment, never a query (doc 06 T5).
// It is read on load and again on every hashchange (the link opened in a tab that
// already shows /reset or /invite changes only the hash, R27), and removed from the
// address bar before any request is sent. A hash without a token changes nothing.
export function useHashToken(): string {
  const [token, setToken] = useState(readToken);
  // A layout effect, not a passive one: the token is gone before the screen is painted.
  useLayoutEffect(() => {
    clearHash();
    const onHashChange = () => {
      const next = readToken();
      if (next !== "") setToken(next);
      clearHash();
    };
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, []);
  return token;
}
