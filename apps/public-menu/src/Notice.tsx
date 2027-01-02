import { useEffect } from "react";
import type { ReactNode } from "react";
import "./page.css";

// The browser tab names what the page shows.
export function useTitle(title: string) {
  useEffect(() => {
    document.title = title;
  }, [title]);
}

// A page that only says something: a heading, and what follows it.
export function Notice({
  title,
  lang,
  children,
}: {
  title: string;
  lang?: string;
  children?: ReactNode;
}) {
  return (
    <main className="notice">
      <h1 lang={lang}>{title}</h1>
      {children}
    </main>
  );
}
