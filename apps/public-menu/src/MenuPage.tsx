import type { components } from "@menuly/api-client";
import { fromDocument, Menu, say } from "@menuly/menu-render";
import type { Locale } from "@menuly/menu-render";
import { Component, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { urlLocale, useLanguage } from "./language";
import { NotFoundPage } from "./NotFoundPage";
import { Notice, useTitle } from "./Notice";
import { PausedPage } from "./PausedPage";
import { dropPlain, hasPlain } from "./plain";
import { ShareButton } from "./ShareButton";
import { strings } from "./strings";

type PublicMenu = components["schemas"]["PublicMenu"];
type Answer = PublicMenu | components["schemas"]["PublicMenuPaused"];
type Read = Answer | "missing" | "failed";

// The restaurant is that of the host: the first label of {slug}.menuly.co.in. The
// address is the one the page preloads (services/api/internal/publicmenu).
async function readMenu(locale: Locale): Promise<Read> {
  const slug = window.location.hostname.split(".")[0] ?? "";
  const query = locale === "en" ? "" : `?locale=${locale}`;
  try {
    const response = await fetch(`/api/public/menus/${slug}${query}`, {
      // A request that hangs is given up, so the page offers to try again.
      signal: AbortSignal.timeout(10_000),
    });
    if (response.status === 404) return "missing";
    return response.ok ? ((await response.json()) as Answer) : "failed";
  } catch {
    return "failed";
  }
}

// What is on screen: an answer and the language it is shown in.
interface Shown {
  read: Read;
  locale: Locale;
}

// A menu that does not have the language of the address shows in English.
const shownIn = (read: Read, asked: Locale): Locale =>
  typeof read === "object" && read.state === "live" && !read.languages.includes(asked)
    ? "en"
    : asked;

// The menu of the restaurant host, in the language of the address, else English.
export function MenuPage() {
  const [first] = useState(urlLocale);
  const [shown, setShown] = useState<Shown>();
  const [languageFailed, setLanguageFailed] = useState(false);
  // Raised to read again.
  const [attempt, setAttempt] = useState(0);
  // The language asked for last, and the answers already read.
  const wanted = useRef(first);
  const read = useRef(new Map<Locale, Answer>());

  useEffect(() => {
    let current = true;
    void readMenu(first).then((answer) => {
      if (!current) return;
      if (typeof answer === "object") read.current.set(first, answer);
      setShown({ read: answer, locale: shownIn(answer, first) });
    });
    return () => {
      current = false;
    };
  }, [first, attempt]);

  // The old menu stays on screen until the answer in the new language is there.
  function choose(locale: Locale) {
    wanted.current = locale;
    setLanguageFailed(false);
    const known = read.current.get(locale);
    if (known) {
      setShown({ read: known, locale });
      return;
    }
    void readMenu(locale).then((answer) => {
      if (wanted.current !== locale) return;
      if (answer === "failed") {
        setLanguageFailed(true);
        return;
      }
      if (typeof answer === "object") read.current.set(locale, answer);
      setShown({ read: answer, locale });
    });
  }

  function retry() {
    setShown(undefined);
    setAttempt((n) => n + 1);
  }

  if (!shown) return <Loading locale={first} />;
  const { read: menu, locale } = shown;
  if (menu === "missing") return <NotFoundPage />;
  if (menu === "failed") return <Failed locale={first} retry={retry} />;
  if (menu.state === "paused") {
    return (
      <PausedPage
        name={menu.name}
        locale={locale}
        onLocale={choose}
        languageFailed={languageFailed}
      />
    );
  }
  return <Live menu={menu} locale={locale} onLocale={choose} languageFailed={languageFailed} />;
}

// Over the menu the server wrote, only a line says what is going on.
function Loading({ locale }: { locale: Locale }) {
  const line = <p role="status">{strings[locale].loading}</p>;
  return hasPlain() ? (
    <div className="menu-banner">{line}</div>
  ) : (
    <main className="notice">{line}</main>
  );
}

function Failed({ locale, retry }: { locale: Locale; retry: () => void }) {
  return hasPlain() ? (
    <div className="menu-banner" role="alert">
      <p>{strings[locale].fullFailed}</p>
      <button type="button" onClick={retry}>
        {strings[locale].tryAgain}
      </button>
    </div>
  ) : (
    <FailedPage locale={locale} retry={retry} />
  );
}

function FailedPage({ locale, retry }: { locale: Locale; retry: () => void }) {
  useTitle(strings[locale].failed);
  return (
    <Notice title={strings[locale].failed}>
      <button type="button" onClick={retry}>
        {strings[locale].tryAgain}
      </button>
    </Notice>
  );
}

// The design's code comes after the answer. Where it does not (a weak signal, or
// an old page after a release), the page says so. React.lazy keeps the failed
// import, so trying again loads the whole page.
class DesignBoundary extends Component<
  { locale: Locale; children: ReactNode },
  { failed: boolean }
> {
  override state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  override render() {
    if (this.state.failed) {
      return <Failed locale={this.props.locale} retry={() => window.location.reload()} />;
    }
    return this.props.children;
  }
}

// Menuly's own site is the address without the restaurant's label.
function siteUrl(): string {
  const { protocol, hostname, port } = window.location;
  const site = hostname.includes(".") ? hostname.slice(hostname.indexOf(".") + 1) : hostname;
  return `${protocol}//${site}${port ? `:${port}` : ""}`;
}

function Live({
  menu,
  locale,
  onLocale,
  languageFailed,
}: {
  menu: PublicMenu;
  locale: Locale;
  onLocale: (locale: Locale) => void;
  languageFailed: boolean;
}) {
  const name = say(menu.name, locale).text;
  useTitle(name);
  useLanguage(locale);
  return (
    <DesignBoundary locale={locale}>
      <main className="menu-page">
        {languageFailed ? (
          <p className="menu-banner" role="alert">
            {strings[locale].languageFailed}
          </p>
        ) : null}
        <Menu
          view={fromDocument(menu)}
          locale={locale}
          onLocale={onLocale}
          phoneBack
          holdPictures
          siteUrl={siteUrl()}
          slots={{ header: <ShareButton locale={locale} name={name} /> }}
          loading={<Loading locale={locale} />}
          onDrawn={dropPlain}
        />
      </main>
    </DesignBoundary>
  );
}
