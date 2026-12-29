import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { LocaleProvider } from "@menuly/i18n";
import { storedLocale } from "@menuly/auth-ui";
import { DashboardApp } from "./DashboardApp";
import type { ShellRoute } from "./routes";
import "./fonts";
import "./tokens.css";

// The one main of both dashboards: each app passes its name and route table.
export function startDashboard(options: { app: "admin" | "restaurant"; routes: ShellRoute[] }) {
  const root = document.getElementById("root");
  if (!root) {
    throw new Error("missing #root element");
  }
  createRoot(root).render(
    <StrictMode>
      <LocaleProvider locale={storedLocale() ?? "en"}>
        <BrowserRouter>
          <DashboardApp app={options.app} routes={options.routes} />
        </BrowserRouter>
      </LocaleProvider>
    </StrictMode>,
  );
}
