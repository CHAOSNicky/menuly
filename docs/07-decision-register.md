# 07 — Decision Register

**Status:** All items below are **open**. Nothing here is decided until the founder confirms. "Rec." is my recommendation. "Blocks" is the earliest stage that needs the answer.

## Blocking Stage 1

| ID | Decision | Options | Rec. | Why it matters |
|---|---|---|---|---|
| D-06 | How restaurants get accounts in Phase 1 | (a) Admin-created + owner invite only (b) Public self-serve signup | (a) for the pilot | Self-serve adds abuse, slug squatting and verification work with no pilot benefit |
| D-07 | Restaurant staff permissions | (a) Fixed roles Owner/Manager/Staff (b) Owner toggles individual permissions per staff | (a); permissions checked individually in code so (b) can come later | Complexity, testability, owner confusion |
| D-08 | Internal team access to restaurants | (a) All internal users can access all restaurants (role-limited, audited) (b) Only assigned restaurants | (a) for pilot size; add assignments when team grows | Least privilege vs operational friction |
| D-09 | MFA for internal accounts | (a) None (b) TOTP optional (c) TOTP mandatory for admins, optional for others | (c) | Internal accounts can see every tenant |
| D-24 | AWS compute and IaC | Compute: ECS Fargate / EC2 + Compose / Lightsail. IaC: Terraform/OpenTofu / CDK. CI: GitHub Actions / other | ECS Fargate, Terraform/OpenTofu, GitHub Actions with OIDC | Cost vs ops burden; repo is already on GitHub |
| D-26 | Error tracking / monitoring | Sentry / CloudWatch only / other | Sentry (or similar) + CloudWatch | Note: most SaaS error trackers store data outside India; keep personal data out of error payloads |
| D-01 | Parent domain(s) | (a) One domain for menus and dashboards (b) Separate registrable domain for public menus | (b) | Cookie/same-site isolation between tenant subdomains and dashboards; can start with placeholder domains |

## Blocking Stage 2

| ID | Decision | Options | Rec. |
|---|---|---|---|
| D-02 | Slug rules and mutability | Rules: `a-z0-9-`, 3–40 chars, reserved list. Mutability: (a) immutable after first publication (b) changeable by admin with redirects from old slug | Rules as proposed; (b) with permanent redirect and no reuse of old slugs |
| D-03 | QR target URL | (a) `https://{slug}.{menu-domain}/?src=qr` (b) `https://{menu-domain}/q/{code}` redirecting to subdomain | (b): survives slug changes, measures QR visits exactly, future-proof for table QRs/custom domains; costs one redirect |
| D-10 | Field classification | Which are governed (need approval): item name? new items? category names? restaurant description? | Governed: item name, description, ingredients, dietary, allergens, portion, photo, translations, restaurant description. Live: price, availability, visibility, order, category names, featured membership, contacts, branding. New items: created as live structure but not public until name/content approved |
| D-11 | Owner-authored governed changes | (a) Owner's save = approval; internal review optional (b) Always internal review before publish | (a); staff-authored changes need owner approval |
| D-13 | Who can publish governed content | (a) Owner only (b) Internal team only (c) Both (d) Auto-publish on approval | (d) auto-publish approved content, plus manual publish/rollback by owner and Operations |
| D-14 | Price model and tax display | (a) Single price only (b) Display-only labelled price options (Half/Full) + "price on request" | (b); explicitly not a selection/customization feature. Plus restaurant setting: prices inclusive/exclusive of GST |
| D-15 | Multiple menus (breakfast/dinner) in Phase 1 | (a) One menu, categories only (b) Multiple menus | (a); schema already supports (b) |
| D-16 | Dietary and allergen taxonomy | Dietary: veg / non-veg / egg + Jain qualifier (or Jain as a class?). Allergen list: which items (e.g. gluten, dairy/milk, peanuts, tree nuts, soy, egg, fish, shellfish, sesame, mustard…) | Controlled lists; allergen status "not provided" vs "declared". Final list after legal/food-safety input |
| D-32 | Public menu rendering | (a) SPA + snapshot (b) Pre-rendered HTML per publication (c) SSR server | (a), with (b) as the fallback if the performance budget is missed |

## Blocking Stage 3

| ID | Decision | Options | Rec. |
|---|---|---|---|
| D-12 | Approval channels | (a) In-app only (b) In-app + team records owner approval given offline with evidence | (b), with allergen/dietary verification needing in-app or explicit evidence |
| D-21 | Client preview delivery | (a) Logged-in dashboard only (b) Signed expiring preview links (view only, no approval) | Both: links for convenience, approval only in-app or via D-12 evidence |
| D-22 | Photos and payment | May photos be published before the photography order is paid? When do rights transfer? | Founder + legal decision; system records payment and rights status either way |
| D-30 | Image formats | WebP + JPEG only / also AVIF | WebP + JPEG in Phase 1; AVIF later (encoding cost, little gain at thumbnail sizes) |
| D-35 | Owner notifications | Email only / email + WhatsApp Business API / email + SMS | Email in Phase 1, WhatsApp evaluated after pilot (needs Business API onboarding and template approval) |
| D-37 | Templates and font catalog | Which 3–5 templates (e.g. photo grid for cafés/desserts, compact list for darshinis/fast food, beverage-centric, premium dine-in) and which fonts | Founder to choose; I can propose wireframes in Stage 0 |

## Blocking Stage 4

| ID | Decision | Options | Rec. |
|---|---|---|---|
| D-17 | Canonical content language | English required for every item / any language can be canonical | English canonical; original-language text kept as reference |
| D-18 | Translation fallback and dish names | Fallback: English per field / hide language until complete / show machine draft (not allowed). Names: translate / transliterate / keep English | Per-field English fallback; dish names transliterated by default (e.g. "Masala Dosa" in Kannada script), with team override; descriptions translated |
| D-25 | AI provider and model | Any provider with vision + PDF input and schema-constrained JSON output, acceptable data terms | Choose after a bake-off on 5–10 real Bengaluru menus (accuracy on prices and Indic scripts, cost, latency) |

## Blocking Stage 5

| ID | Decision | Options | Rec. |
|---|---|---|---|
| D-04 | Public menu when trial/subscription lapses or restaurant suspended | (a) Keep showing last publication for a grace period then neutral page (b) Immediately neutral "menu unavailable" page (c) Keep showing indefinitely | (a); grace length TBD. QR never leads to an error or another business |
| D-05 | Trial start trigger | (a) Account creation (b) First publication (c) Manual by team | (b), with (c) override |
| D-19 | Filter and tag vocabulary | Which taste/attribute tags (spicy, sweet, tangy, hot drink, cold drink, …), per restaurant type | Platform list; filters shown only when items use them |
| D-20 | "Combos and offers" section | Section only / with discount (strike-through) pricing | Section only in Phase 1 |
| D-23 | Analytics definitions | See below | See below |
| D-34 | Search-engine indexing of public menus | Indexable / `noindex` / per-restaurant setting | Per-restaurant setting, default indexable after first publication |
| D-38 | "Powered by" mark on public menus | Shown / hidden / plan-dependent | Small footer mark (marketing) unless you prefer otherwise |
| D-39 | Payment gateway and recurring billing | Manual records only / gateway (with UPI mandates) | Manual records during pilot; choose gateway after pricing is set |

### D-23 proposed analytics definitions

| Metric | Proposed definition |
|---|---|
| QR visit | A `menu_open` arriving through `/q/{code}` (requires D-03 option b) |
| Total visit | Any `menu_open` (QR + direct + shared link) |
| Session | Events from one browser tab with ≤ 30 min inactivity |
| Unique visitor | Option A: random ID in `localStorage`, rotated every 30 days, never linked to IP — supports daily/weekly/monthly uniques. Option B: daily-rotating salted hash of truncated IP + coarse UA, salt destroyed daily — no device storage, but only **daily** uniques are possible. Rec.: A, disclosed in the privacy notice, subject to legal review |
| Item view | Opening an item detail (modal or page). Repeated opens in the same session count once ("viewing sessions"), raw opens also kept |
| Category view | Tapping a category tab, or a category section staying ≥ 50% visible for ≥ 1 s; once per session |
| Language preference | Language active at the end of each session |
| Reporting zone | Asia/Kolkata; weeks Monday–Sunday |
| Retention | Raw events 90 days; daily aggregates for the life of the account + 12 months |

## Non-blocking / later

| ID | Decision | Notes |
|---|---|---|
| D-27 | Backup retention, RPO/RTO, Multi-AZ | Rec.: PITR 14 days, RPO ≤ 15 min, RTO ≤ 4 h, Multi-AZ before scaling beyond pilot |
| D-28 | Dashboard UI language | Rec.: English only in Phase 1; revisit with pilot feedback |
| D-29 | Pilot start | **Direction agreed by founder:** thin end-to-end release first. Open: whether any photo workflow is included in the first pilot (see `08-pilot-success-criteria.md` §1) |
| D-31 | Media and analytics retention on churn | Requires legal/contract input; ties to photo ownership |
| D-33 | Product name and domain | Repo is named `menuly`; handover says "Menu Content Studio" is a working name. Confirm which name to use in code (package names, emails) |
| D-36 | Owner login method | Email/password is confirmed. Question is only whether phone OTP should be pulled forward (needs SMS provider + TRAI DLT registration) |
| D-40 | Internal work assignment | Rec.: simple assignee fields and filters in Phase 1, no workflow engine |
| — | Handover §22 items not repeated above | Prices, setup fee, package bands, travel charges, revision limits, SLAs, GST/invoicing, refund/cancellation, legal wording: business decisions, not needed to start engineering; system stores them as data |
