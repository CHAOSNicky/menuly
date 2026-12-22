# Menuly — Product Overview

**Purpose:** a short introduction to the product, with links to the documents that own each fact. The [decision register](07-decision-register.md) is authoritative; if this overview differs, the register wins. What is finished and what comes next: [`STATUS.md`](STATUS.md).

## 1. What Menuly is

Menuly gives restaurants in Bengaluru, of any type, a branded, mobile-friendly, browse-only digital menu in English, Kannada, Hindi and Tamil. It is software plus an optional managed photography and content service.

1. The Menuly team creates the restaurant, enters its menu, and prepares photos and translations.
2. The Owner or a Manager approves the content.
3. Menuly publishes the approved content at `{slug}.menuly.co.in`.
4. Customers scan one permanent QR code and read the menu.
5. Owners, Managers and Staff keep prices and availability current themselves.

The first release is a pilot with 5–10 restaurants, each on a 30-day free trial from its first publication.

## 2. The three applications

| Application | Address | Who uses it |
|---|---|---|
| Public menu | `{slug}.menuly.co.in`; the QR opens `menuly.co.in/q/{code}` | Customers, without an account |
| Restaurant dashboard | `app.menuly.co.in` | Owner, Managers, Staff |
| Admin dashboard | `admin.menuly.co.in` | The Menuly team: Platform Owner, Menuly Admin, Photographer, Support |

What each role may do: [domain model §6](04-domain-model.md#6-permission-matrix-c-d-41-d-41a).

## 3. Confirmed product basics

These come from the founder's original brief and have no decision ID:

- Bengaluru first, all restaurant types; one individually branded menu per restaurant.
- Browse-only: no cart, checkout, food-order payment, POS integration or native app, and no custom domains at launch.
- Revenue: a setup fee, a simple recurring subscription, and optional photography packages by item count.
- Prices are never hard-coded, and figures the documents leave open are never invented.

## 4. Product guardrails

1. Never publish unapproved content. Only Menuly publishes, after Owner or Manager approval (D-13).
2. Food images show the actual dish. No stock images. AI-generated images only under D-99.
3. Dietary and allergen information is verified by the restaurant. AI output is a draft, never verified information, and AI translations never publish themselves.
4. Never invalidate or reassign a QR code; never reuse a slug (D-02, D-03).
5. No dish, category or language analytics in the pilot (D-23); do not over-collect customer data.
6. Do not describe technical controls as legal compliance (D-71, D-96).
7. No Phase 2 capability because it is convenient; no premature microservices (D-57).
8. Optional fields and presentation stay configurable.

## 5. Where each fact lives

| Question | Document |
|---|---|
| What is finished, next, open, or waiting for the founder? | [Status](STATUS.md) |
| Which decisions are in force? | [Decision register](07-decision-register.md) |
| What must the product do? Exclusions, Phase 2 candidates, menu fields, budgets | [Requirements](02-prd.md) |
| How is it built? Hosts, security, publishing, photos, API | [System architecture](03-system-architecture.md) |
| Terms, states, permissions, rules that always hold | [Domain model](04-domain-model.md) |
| Tables, tenant isolation, retention | [Database design](05-database-design.md) |
| In which order is it built? Tests, known limits | [Roadmap](06-implementation-plan.md) |
| When is the pilot a success? | [Pilot success criteria](08-pilot-success-criteria.md) |
| Events, reports, alerts, logs | [Observability plan](09-pilot-observability-plan.md) |
| Server, cost, deploy, backups, setup facts | [AWS infrastructure](10-aws-infrastructure-options.md) |
| What must be true before launch? Pilot, legal and per-restaurant gates | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) |
| How does Claude work on this project? | [Development workflow](13-development-workflow-and-tooling.md), [`CLAUDE.md`](../CLAUDE.md) |
