# 01 — Discovery Review: Understanding, Risks and Challenges

**Status:** Historical review (first draft). The founder answered the challenges on 2026-12-10; outcomes are summarised below and tracked in [`07-decision-register.md`](07-decision-register.md). The body of this document is kept as written for traceability; where it conflicts with the register, **the register wins**.

### Outcome of the challenges (2026-12-10)

| Challenge | Outcome |
|---|---|
| C1 Scope vs pilot | Thin end-to-end release first; Phase 1 scope kept (D-29, confirmed) |
| C2 Owner approvals via WhatsApp | External approvals recorded by employees with evidence; owner is the approver (D-12, confirmed). Email/password kept |
| C3 Translation approval | Owner approves languages they understand; Menuly team approves the rest; per-language status (D-64, confirmed) |
| C4 Allergens | Central reviewed list with three explicit states (D-16, partly confirmed) |
| C5 Multiple prices | Price collection with non-selectable labels, price on request, tax display (D-14, confirmed) |
| C6 QR permanence | `menuly.co.in/q/{code}` redirect (D-03, confirmed); expiry behaviour open (D-04) |
| C7 Trial timing | **30-day** trial from first successful publication (D-05, confirmed); replaces the 7-day trial stated below |
| C8 Analytics definitions | First pilot: QR opens and visits only (D-23, confirmed); uniques open |
| C9 Batched review | Recommended; part of the proposed design |
| C10 "Published" as state | Approval and publishing separated; immutable snapshots (D-13, D-62, confirmed) |
| C11 Per-staff permissions | Predefined roles with capability-based authorization (D-07, confirmed) |
| C12–C16 | Remain recommendations or open items in the register |
| §4 Separate menu domain | Not adopted: single parent domain `menuly.co.in` (D-01, confirmed) |

---

## 1. Product understanding (playback)

Menu Content Studio is a multi-tenant SaaS product, launching in Bengaluru, that gives any kind of restaurant a branded, browse-only digital menu on its own subdomain (`{slug}.{domain}`), reached through one permanent QR code. Customers open it in a mobile browser, pick one of four languages (English, Kannada, Hindi, Tamil), browse categories, search and filter, and view real food photographs and verified item details. They then order with staff as usual. There is no cart, checkout, payment or POS integration.

The business is **software plus a managed content service**. The software alone is not the differentiator: the company's team does onboarding, reviews AI-drafted menu extraction and translations, photographs or edits real dishes, and gets the owner's approval before anything sensitive goes live. Revenue is a setup fee, one recurring subscription (7-day trial), and optional photography packages priced by item count. All prices are TBD until a 5–10 restaurant pilot validates the model.

Three experiences share one backend: the **public menu**, the **restaurant dashboard** (owner and staff, role-based), and the **internal admin dashboard** (platform owner and team). The preferred stack is React + TypeScript, Go, PostgreSQL, S3 + CloudFront in AWS Mumbai, a vision-capable LLM for drafts, a monorepo, and a modular monolith.

The non-negotiable product principles are:

1. Real photographs of the actual dish. No synthetic or misleading imagery.
2. Ingredient, dietary and allergen information is authoritative only when the restaurant has verified it. AI output is a draft.
3. Nothing unapproved reaches the public menu.
4. The printed QR code never breaks.
5. Phase 1 stays lean: no ordering, no customization builder, no multi-branch, no automated image editing.

## 2. Confirmed decisions (preserved)

All decisions in handover §3 are treated as fixed. The ones with the largest architectural consequences are:

| # | Confirmed decision | Architectural consequence |
|---|---|---|
| 1 | Multi-tenant SaaS, shared DB initially | Tenant scoping on every table, RLS as a second control, design for later tenant extraction |
| 2 | `{restaurant-slug}.{your-domain}` URLs | Wildcard DNS + TLS, host-based tenant resolution, slug governance |
| 3 | One permanent restaurant-level QR | QR target must survive branding/template changes (and, we argue, slug changes) |
| 4 | Owner edits basic info, prices, availability directly | Two classes of data: "live" fields vs approval-governed content |
| 5 | Descriptions, ingredients, photos follow review/approval | Revisioned content with explicit state machines |
| 6 | Company team prepares, owner approves before publication | Review requests, recorded approvals (actor + timestamp) |
| 7 | Four languages, manual selector | Per-locale translation records with their own workflow and fallback |
| 8 | Configurable templates (3–5), owner-managed branding | Template = code + validated config; branding constraints for accessibility |
| 9 | Manual image editing; originals and edited kept | Private originals, approved masters, public derivatives |
| 10 | Browse-only | No order or payment domain for food |
| 11 | Single outlet per account | `restaurant` = tenant = outlet in Phase 1; schema leaves room for a parent organisation later |
| 12 | 7-day trial, one plan, prices configurable | Plans/prices as data, never constants |
| 13 | Analytics list in §9 | Event model + daily aggregates in Asia/Kolkata (to confirm) |
| 14 | Modular monolith, monorepo | One Go binary (API + worker modes), three static frontends |

## 3. Unresolved decisions

Handover §22 lists the TBD items. This review adds further items discovered during analysis. All are consolidated, with options and a recommendation, in [`07-decision-register.md`](07-decision-register.md). Section 5 below explains the most important ones.

## 4. Assessment of the proposed technology stack

**Verdict: the stack is appropriate and should be kept.** Specific notes:

| Layer | Assessment | Recommendation |
|---|---|---|
| React + TypeScript | Right for both dashboards. The public menu has different needs (first-load speed on mid-range Android over patchy 4G) and must be built to a strict budget. | Vite-based SPAs. Public menu is a small, separately built bundle that reads one published JSON snapshot. Revisit server rendering only if measured performance misses the budget (see `03-system-architecture.md` §7). |
| Go | Good fit: single static binary, strong concurrency for jobs, low hosting cost. | `net/http` (Go 1.22+ routing) or `chi`, `pgx`, `sqlc` for typed SQL, `goose` for migrations, `slog` for logs. |
| PostgreSQL | Excellent fit. It can also replace Redis and a queue in Phase 1. | Row-Level Security as a second isolation layer; JSONB for published snapshots; a Postgres-backed job queue (River) instead of SQS/Redis. |
| S3 + CloudFront, `ap-south-1` | Correct. | Two buckets: private (originals, source menus, evidence) and public-derivatives (served only through CloudFront with Origin Access Control). Wildcard certificate for CloudFront must be issued in `us-east-1` (ACM requirement). |
| Redis | Not needed in Phase 1. Rate limiting, sessions, jobs and caching are all covered by Postgres, in-process limits and CloudFront. | Add only on a measured need. |
| Vision LLM | Appropriate for extraction and translation drafts. | Provider-agnostic interface; persist raw outputs, prompt version and model id for every run (D-25). |
| Monorepo | Appropriate. | `pnpm` workspaces for TS, one Go module under `services/api`. No Nx/Turborepo until build times justify it. |
| Three frontends | Acceptable because all three are static SPAs (cheap to deploy separately). The two dashboards share most menu-editing UI. | Share via packages (`ui`, `api-client`, `menu-render`), so the dashboards' "preview" renders exactly the same template code as the public menu. |

## 5. Challenges to assumptions

Each item states the assumption in the handover, why it may not hold, and what I recommend. None of these change a confirmed decision without your approval.

### C1. Phase 1 scope is large relative to a 5–10 restaurant pilot
The confirmed Phase 1 is effectively a complete product (three apps, AI extraction, four-language translation workflow, photography operations, analytics, subscription records). For 5–10 restaurants, several of these could be done by hand for the first weeks. The risk is that the pilot starts late and validates less.
**Recommendation:** Keep the Phase 1 scope as confirmed, but order the build so that a *pilot-usable* slice exists early (manual entry → approval → publish → public menu → QR), and let the first pilot restaurants start while extraction, translation tooling and analytics are finished. See D-29 and the stage order in `06-implementation-plan.md`.

### C2. Owners may not use a dashboard or email for approvals
In practice many small-restaurant owners in Bengaluru live on WhatsApp and phone calls, rarely check email, and may never log in. The confirmed workflow needs an owner approval "recorded with actor and timestamp". If owners approve on WhatsApp, the system has no trustworthy record, and allergen verification becomes the team's word.
**Recommendation:** Support two approval channels, both auditable: (a) in-app approval by the owner (preferred), and (b) *approval recorded by internal staff on the owner's behalf*, which requires attaching evidence (for example a screenshot of the owner's message) and is labelled as such in the audit log. Allergen/dietary verification should require channel (a) or explicit evidence. See D-12. Separately, confirm that email/password is still right for owners or whether phone OTP should be prioritised earlier (D-36). Note: SMS OTP in India requires DLT registration of sender and templates, which takes time.

### C3. Owners cannot meaningfully approve translations in languages they do not read
A Tamil-speaking owner may not read Kannada; many owners will not verify Hindi. Owner "approval" of such translations is a rubber stamp, and the restaurant may later dispute a mistranslation.
**Recommendation:** Keep owner approval (confirmed), but make the internal linguistic review the quality gate, record *which reviewer* checked each language, and let the owner approve per language (they can approve English and Kannada now and Tamil later). Display falls back to English for unapproved languages (D-18).

### C4. Dietary and allergen data must not be free text or machine-translated
If allergens are free text, they get mistranslated ("may contain nuts" becoming something else in Tamil), are impossible to filter, and are ambiguous. A missing allergen field must never look like "contains no allergens".
**Recommendation:**
- Dietary class and allergens are **controlled vocabularies** (codes), with labels translated once by the platform and reviewed by a fluent person. Only free-text *ingredients* and *descriptions* go through per-item translation.
- Allergen status distinguishes `not_provided` from `declared` (a declared empty list means "contains none of the listed allergens"). The public menu shows "Allergen information not provided — please ask staff" for `not_provided`.
- Every sensitive field records provenance (`ai_extracted`, `team_entered`, `restaurant_provided`) and who verified it.
- A restaurant-level allergen disclaimer text (wording requires legal review).
See D-16.

### C5. Indian menus commonly have more than one price per item
"Half ₹140 / Full ₹240", "Regular / Large", "Single / Double" are everywhere, especially in biryani, Chinese, juice and shake shops. Phase 1 excludes *size selection* (an interactive customizer). But a single `price` field would force restaurants to split one dish into two items, which looks wrong and doubles photo and translation work. Some items are also "price on request" (seafood by weight, seasonal).
**Recommendation:** Support **display-only price options** (a short list of label + price, e.g. "Half / Full"), with no selection behaviour, and a `price_on_request` type. This is not a customization builder: nothing is selected or ordered. Also add a restaurant-level setting for tax display ("Prices inclusive/exclusive of GST"). See D-14. This needs your explicit approval because it touches the confirmed "sizes are Phase 2" line.

### C6. "Permanent QR" can still break: slug changes and lapsed subscriptions
The handover protects QR codes from branding and template changes. Two other events can break a printed QR:
1. **Slug change** (restaurant renames, typo fixed). If the QR encodes `slug.domain`, the old printed code dies.
2. **Subscription lapse.** What does a customer see when scanning in a restaurant whose trial ended?

**Recommendation:** Encode a stable, slug-independent short URL in the QR (for example `https://{menu-domain}/q/{code}`), which redirects to the current subdomain. This also gives an accurate "QR scan" metric (QR visits vs direct visits), and later allows table-specific QRs and custom domains without reprinting. The cost is one extra redirect (~one round trip). Alternative: encode `https://{slug}.{domain}/?src=qr` and make slugs immutable after first publication (with history-based redirects for exceptional renames). See D-02, D-03. For lapsed subscriptions, decide between keeping the menu up with a grace period, a neutral "menu unavailable" page, or freezing the last publication (D-04).

### C7. A 7-day trial may expire before the menu even goes live
Onboarding involves extraction, data collection, photography, editing, revisions and translation review. That can take weeks. If the trial starts at account creation, it is over before customers see the menu.
**Recommendation:** Start the trial at **first publication** (or manually by the team), not at account creation. Also consider that 7 days of analytics is thin evidence for an owner deciding to pay. Trial length is confirmed; only the start trigger is open (D-05).

### C8. Analytics definitions are partly unmeasurable as worded
- "Total QR scans": the platform can only see page loads. With the `/q/{code}` redirect (C6) we can count **QR-originated visits** accurately and separately from direct/shared-link visits. Without it, we can only count all landing visits.
- "Unique visitors": accurate weekly/monthly uniques require a persistent identifier. A cookieless daily-rotating hash (privacy-friendly) only supports *daily* uniques. A random first-party ID in `localStorage` supports weekly/monthly uniques but is more personal-data-like under the DPDP Act, 2023.
- "Most-viewed categories": in a scrolling menu, a category "view" must be defined (tab tap? section visible for ≥1 s?).

**Recommendation:** see D-23 for concrete proposed definitions. Settle them before Stage 5, and show definitions as tooltips in the dashboard so numbers are honest.

### C9. Per-item approval will be tedious
A 120-item menu with photos and four languages could mean 600+ approval actions. Owners will stop responding.
**Recommendation:** Group work into **review requests** (batches) prepared by the team: "Starters — descriptions and photos". The owner approves the whole batch or flags individual items. Each item decision is still recorded individually for audit.

### C10. "Published" should not be a state on individual content records
The handover lists `published` as a state in the item, media and translation state machines. If "published" is a flag on each record, the public menu becomes a query over many tables with many filters, and one missed filter leaks drafts.
**Recommendation:** Content records end at `approved`. **Publishing creates an immutable snapshot** (one JSON document per publication) that contains only approved, public-safe fields. The public API reads only snapshots. "Is this published?" is answered by "is it in the current snapshot?" This is the single strongest control against draft leakage. (The handover explicitly asks for explicit state modelling, so this is a refinement, not a reversal.)

### C11. Owner-granted per-staff permissions add cost with little pilot value
"Restricted access based on owner-granted permissions" can mean per-person permission toggles. That is more UI, more test combinations, and more confusion for owners.
**Recommendation:** Phase 1 ships fixed restaurant roles (Owner, Manager, Staff) with documented permission sets (see `04-domain-model.md` §5). Owners grant access by choosing a role. Internally permissions are still checked individually, so custom roles can be added later without rework (D-07).

### C12. Brand fonts and Indic scripts
Most attractive Latin display fonts have no Kannada, Devanagari or Tamil glyphs. Indic fonts are also large (hundreds of KB). Tamil and Kannada strings are often much longer than English and can break card layouts.
**Recommendation:** The font catalog pairs each Latin brand font with tested Noto (or equivalent) fallbacks per script, loaded only for the selected language, subset where possible. Templates are tested with long Tamil and Kannada strings as fixtures.

### C13. Manual workflow capacity
At ~100 items per restaurant, 10 pilot restaurants mean ~1,000 photos to edit and ~3,000 translated item texts to review. This is the main operational risk of the business model.
**Recommendation:** Record timestamps for every workflow transition so the pilot measures team-hours per restaurant directly. This answers handover §19 ("How much team time does onboarding require?") with data rather than estimates.

### C14. Photo ownership "after payment" needs system state
If the restaurant owns photographs only after payment, the system must know whether the related service order is paid, and the team must know whether unpaid photos may be published.
**Recommendation:** Link photography jobs to service orders with payment state and a rights status (`company_held` → `transferred`). Whether unpaid photos may be published is a business/legal decision (D-22). No legal wording will be invented.

### C15. Source menus may not be in English
Some local eateries have menus in Kannada or Tamil only.
**Recommendation:** Treat **English as the canonical content language** in Phase 1 (every item must have an English name; other languages are translations of the English revision). Extraction from a non-English menu produces both the original text (kept as a reference) and an English draft. Confirm (D-17).

### C16. Possible regulatory display obligations
FSSAI labelling and display regulations may impose menu-display requirements on some food businesses (for example veg/non-veg marking, allergen or nutrition information for certain categories of establishment). I am not asserting what applies; this needs legal confirmation. The data model will support veg/non-veg/egg marking and allergens either way.

## 6. Technical risks

| # | Risk | Impact | Likelihood | Mitigation |
|---|---|---|---|---|
| R1 | Cross-tenant data access (bug in a query or handler) | Severe (trust, legal) | Medium | Authorization middleware + tenant-scoped repository types + Postgres RLS + composite tenant foreign keys + automated isolation tests on every endpoint |
| R2 | Draft or unapproved content shown publicly | Severe | Medium | Public API reads only immutable publication snapshots; snapshot builder has an explicit allow-list of fields; tests assert drafts never appear |
| R3 | Stale price/availability on public menu | High (customer disputes at the counter) | Medium | Live fields trigger an automatic re-publication; public endpoint uses a short CDN TTL (target ≤ 60 s propagation) instead of path invalidation |
| R4 | Slow public menu on mid-range Android / weak in-restaurant signal | High (the core experience) | High | Performance budget, responsive WebP derivatives, lazy images, per-script font loading, small JS bundle, long-lived immutable caching |
| R5 | Malicious or broken uploads (decompression bombs, polyglots, SVG script, huge HEIC) | High | Medium | Direct-to-S3 upload into quarantine, size limit enforced by signed policy, server-side magic-byte sniffing and full decode with pixel limits, re-encode before any public use, no SVG in Phase 1 |
| R6 | Dashboard cookies exposed to tenant subdomains | High | Low–Medium | Host-only cookies (never `Domain=.domain`); dashboards on separate hosts (ideally a separate registrable domain from public menus, D-01) |
| R7 | AI extraction errors (wrong prices) silently imported | High | High | Extraction lands in a staging area; every row needs human acceptance; prices shown next to the source crop; nothing auto-applies |
| R8 | Mistranslated allergen or dietary information | Severe (health) | Medium | Controlled vocabularies with pre-reviewed labels (C4); free text never machine-published |
| R9 | Background jobs fail silently (extraction, derivatives, re-publication) | Medium | Medium | Postgres-backed jobs with retries, visible failed-job list in admin, alerting on failure |
| R10 | Backups exist but restore is untested | Severe | Medium | RDS PITR + scheduled restore drill documented in a runbook before pilot |
| R11 | Slug squatting / brand impersonation | Medium | Low in pilot | Admin-created accounts in pilot (D-06), reserved-slug list, manual slug approval |
| R12 | Low owner engagement stalls approvals | High (business) | High | Batched review requests, owner notifications, recorded offline approval (C2, C9) |
| R13 | Image quality from WhatsApp-compressed or HEIC originals | Medium | High | Accept HEIC; record original dimensions; flag images below a minimum resolution |
| R14 | Scope creep during pilot | Medium | High | Feature requests logged, not built; Phase 1 exclusions list enforced |

## 7. Requirements missing from the handover

These gaps are not decisions I will make silently; each is either proposed in the PRD as a recommendation or listed in the decision register.

1. **Restaurant lifecycle:** suspend, churn, reactivate, delete, data export. What happens to media and analytics on churn (D-31).
2. **Notifications:** how owners learn that a review is waiting (email at minimum; WhatsApp later) (D-35).
3. **Internal "act on behalf" mode:** the team will edit inside a restaurant's account. Every such action must be audited as "internal user X acting for restaurant Y".
4. **Concurrency:** owner edits price while team edits description. Use optimistic locking (`version` column) and separate live vs governed fields.
5. **Tax display:** GST inclusive/exclusive note (D-14).
6. **Menu ordering:** sort order for categories and items; drag-and-drop in the dashboard.
7. **Image alt text:** accessibility; default to the item name in the selected language.
8. **Search behaviour across scripts:** a customer viewing the Kannada menu may still type "paneer" in Latin letters. Search should match English and the active language.
9. **Browser support:** Android Chrome, iOS Safari, and the in-app browsers opened by QR scanners (Google Lens, camera apps, Paytm/PhonePe scanners). These in-app browsers often clear storage, which affects unique-visitor counting.
10. **Legal pages on the public menu:** privacy notice, terms; whether analytics need a notice/consent (D-23).
11. **Search-engine indexing:** should public menus be indexable by Google (useful for restaurants) or `noindex` (D-34)?
12. **Dashboard language:** English only in Phase 1, or Kannada UI for owners (D-28)?
13. **Opening hours / "currently open":** not requested; recommend excluding from Phase 1 beyond a free-text field.
14. **Environments and release process:** local, staging, production; who approves a production deploy.
15. **Support and incident process:** who answers when a restaurant says "my menu is down".
