import type { ReactNode } from "react";
import { LanguageSwitch } from "./LanguageSwitch";
import "./auth.css";

export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  return (
    <main className="auth-page">
      <div className="auth-bar">
        <span className="auth-brand">Menuly</span>
        <LanguageSwitch />
      </div>
      <section className="auth-card">
        <h1>{title}</h1>
        {children}
      </section>
    </main>
  );
}
