import { useLayoutEffect, useState } from "react";

// What an emailed link carries: the token and, on an invitation, the language of its email.
interface HashLink {
  token: string;
  lang: string;
}

function readLink(): HashLink {
  const params = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  return { token: params.get("token") ?? "", lang: params.get("lang") ?? "" };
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
// already shows /reset or /invite changes only the hash, R27), and the whole fragment
// is removed from the address bar before any request is sent. A hash without a token
// changes nothing.
export function useHashLink(): HashLink {
  const [link, setLink] = useState(readLink);
  // A layout effect, not a passive one: the token is gone before the screen is painted.
  useLayoutEffect(() => {
    clearHash();
    const onHashChange = () => {
      const next = readLink();
      if (next.token !== "") setLink(next);
      clearHash();
    };
    window.addEventListener("hashchange", onHashChange);
    return () => window.removeEventListener("hashchange", onHashChange);
  }, []);
  return link;
}

export function useHashToken(): string {
  return useHashLink().token;
}
