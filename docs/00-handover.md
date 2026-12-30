# Menuly — Product Overview

**Purpose:** a short introduction to the product, with links to the documents that own each fact. The [decision register](07-decision-register.md) is authoritative; if this overview differs, the register wins. What is finished and what comes next: [`STATUS.md`](STATUS.md).

## 1. What Menuly is

Menuly gives restaurants in Bengaluru, of any type, a branded, mobile-friendly digital menu in English, Kannada, Hindi and Tamil, with ordering from the table, a kitchen view and bills. It is software plus an optional managed content service; a photography service comes in the next phase (D-182).

1. The Menuly team creates the restaurant, drafts its menu from a photo or PDF with an AI reader, corrects it, and prepares photos and translations.
2. An Owner or Manager approves the menu, and it goes live at `{slug}.menuly.co.in`. A restaurant can also upload, correct and publish its menu itself.
3. After that Owners and Managers edit with one Save that is live at once. When they ask, the team makes a change for them, with proof of the request, and the Owner is told.
4. Diners scan the restaurant's QR to read the menu, or their table's QR to order. The waiter confirms the first order with a PIN at the table (D-170). The order goes to staff or the kitchen, and the table gets one bill.
5. Owners, Managers and Staff keep prices and availability current themselves.

What of this is built: [`STATUS.md`](STATUS.md).

The first release is a pilot with 5–10 restaurants, each on a 30-day free trial from its first publication.

## 2. The three applications

| Application | Address | Who uses it |
|---|---|---|
| Public menu | `{slug}.menuly.co.in`; the QR opens `menuly.co.in/q/{code}` | Customers, without an account |
| Main website | `menuly.co.in`; the privacy notice at `/privacy/` | Anyone |
| Restaurant dashboard | `app.menuly.co.in` | Owner, Managers, Staff |
| Admin dashboard | `admin.menuly.co.in` | The Menuly team: Platform Owner, Menuly Admin, Photographer, Support |

What each role may do: [domain model §6](04-domain-model.md#6-permission-matrix-c-d-41-d-41a-d-115-to-d-117-d-120-d-143-d-144).

## 3. Confirmed product basics

These come from the founder's original brief, as changed by the decisions named:

- Bengaluru first, all restaurant types; one individually branded menu per restaurant.
- Ordering, bills and table QR codes are part of the product (D-121 to D-134), and so are takeaway, also from home, and the upload of delivery app orders (D-146 to D-154), and coupons and offers for customers who join (D-177 to D-179). Menuly takes no payment for food itself: the diner pays in their own UPI app or at the counter (D-130), and an advance for takeaway goes straight to the restaurant (D-149). No POS integration, no native app, no Windows app for billing (D-159), and no custom domains at launch.
- Revenue: a setup fee, a recurring subscription with more than one plan (D-138), and, in the next phase, optional photography packages by item count (D-182).
- Prices are never hard-coded, and figures the documents leave open are never invented.

## 4. Product guardrails

1. A menu goes live only when an Owner or Manager publishes or approves it. After onboarding the Menuly team changes it only when the restaurant asks, with proof recorded before saving, and the Owner is told. Menuly can always hide a wrong item or pause a menu (D-116, D-143, D-144).
2. Food images show the actual dish. No stock images. AI-generated images only under D-99.
3. A person checks all AI output before it goes live (D-145). Dietary and allergen information is confirmed by an Owner or Manager, never by AI; unconfirmed details show as "not provided" (D-117).
4. Never invalidate or reassign a QR code, a table's included; never reuse a slug (D-02, D-03).
5. No dish, category or language analytics in the pilot (D-23); the only details kept about a customer are a phone number, optional at a table and required for takeaway from home, and the name on a takeaway order, only for that order and its bill, for 30 days (D-132); and for a customer who joins for coupons, the number and the spend at that restaurant, until they leave or have not visited for 12 months (D-178). No detail of a delivery app's customer is saved (D-154).
6. Do not describe technical controls as legal compliance (D-71, D-96).
7. No feature the register does not hold, because it is convenient; no premature microservices (D-57).
8. Optional fields and presentation stay configurable.

## 5. Where each fact lives

| Question | Document |
|---|---|
| What is finished, next, or waiting for the founder? | [Status](STATUS.md) |
| Which decisions are in force? | [Decision register](07-decision-register.md) |
| What must the product do? Exclusions, later candidates, menu fields, budgets | [Requirements](02-prd.md) |
| How is it built? Hosts, security, publishing, photos, API | [System architecture](03-system-architecture.md) |
| Terms, states, permissions, rules that always hold | [Domain model](04-domain-model.md) |
| Tables, tenant isolation, retention | [Database design](05-database-design.md) |
| In which order is it built? Tests, known limits | [Roadmap](06-implementation-plan.md) |
| When is the pilot a success? | [Pilot success criteria](08-pilot-success-criteria.md) |
| Events, reports, alerts, logs | [Observability plan](09-pilot-observability-plan.md) |
| Server, cost, deploy, backups, setup facts | [AWS infrastructure](10-aws-infrastructure-options.md) |
| What must be true before launch? Pilot, legal and per-restaurant gates | [Prerequisites and launch gates](12-prerequisites-and-launch-gates.md) |
| How does Claude work on this project? | [Development workflow](13-development-workflow-and-tooling.md), [`CLAUDE.md`](../CLAUDE.md) |
