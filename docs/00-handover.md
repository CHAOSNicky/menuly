> **Repository note (added 2026-12-10):** this is the original founder handover, kept unchanged as the historical source. Some of its decisions have since been replaced by the founder, for example the 7-day trial (now 30 days from first publication). The current status of every decision is in [`07-decision-register.md`](07-decision-register.md); superseded statements are listed in its §3.

# Menu Content Studio --- Product & Engineering Handover

**Document purpose:** Transfer the product vision, business decisions,
Phase 1 requirements, proposed technical direction, and open questions
into a new Claude session.

**Status:** Discovery decisions captured; ready for product planning and
implementation planning.\
**Initial market:** Bengaluru, India\
**Product model:** Multi-tenant SaaS + optional managed
photography/content service\
**Pricing:** To be decided after pilot validation

------------------------------------------------------------------------

## 1. Instructions for Claude

Treat this document as the current source of truth for the project.

### Working rules

1.  Preserve the decisions marked **Confirmed**. Do not silently change
    them.
2.  Distinguish confirmed requirements from recommendations,
    assumptions, and TBD items.
3.  Do not invent pricing, legal terms, integrations, customer numbers,
    or business commitments.
4.  Before making a material product or architecture decision that is
    not covered here, explain the options and ask the founder.
5.  Keep Phase 1 focused. Do not implement Phase 2 capabilities merely
    because they are technically convenient.
6.  Prefer a modular monolith initially over premature microservices.
7.  Design tenant isolation, authorization, auditability, and image
    ownership carefully from the beginning.
8.  Food images must represent the actual dish. Do not generate
    substitute food images or make edits that misrepresent ingredients,
    portion size, or presentation.
9.  All ingredient, dietary, and allergen information must be verified
    and approved by the restaurant. AI extraction or translation is a
    draft, not an authoritative source.
10. Write tests, migrations, API contracts, documentation, and
    operational instructions as part of implementation---not as an
    afterthought.

### How Claude should start

First, summarize the product and decisions back to the founder. Then
propose: - a prioritized Phase 1 scope, - a domain model and modular
architecture, - a phased implementation plan, - the key unresolved
decisions that block implementation.

Do not generate a large codebase before the founder approves the plan.

------------------------------------------------------------------------

## 2. Product overview

### Product name

**Menu Content Studio** is the working product name. Final brand
identity, domain, and legal name are TBD.

### One-line description

A platform that helps restaurants create and publish attractive,
individually branded digital menus using real food photographs and
verified item information, accessible through a restaurant-specific web
address and QR code.

### Product vision

Give every restaurant a high-quality digital menu that makes it easy for
customers to understand what each dish looks like and what it
contains---without requiring customers to install an app or use an
online ordering flow.

The platform combines: - restaurant-facing menu management software, -
an internal operations dashboard, - professional photography and manual
image-editing services, - AI-assisted menu extraction and translation
with human review, - branded public menu websites, - QR code
generation, - basic menu analytics.

### Core value proposition

**For restaurants:** A branded digital menu that is easy to maintain,
with optional professional content and photography support.

**For customers:** Scan a QR code, browse real dish photos and useful
item details, choose a language, and order directly with restaurant
staff.

**For the company:** Recurring SaaS revenue plus setup and optional
photography/content-service revenue.

------------------------------------------------------------------------

## 3. Confirmed business decisions

  -----------------------------------------------------------------------
  Topic                               Confirmed decision
  ----------------------------------- -----------------------------------
  Initial market                      Bengaluru, India

  Target customer types               All restaurant types

  Product model                       SaaS + optional managed service

  Restaurant identity                 Each restaurant has an individually
                                      branded menu

  Menu presentation                   Configurable templates

  Initial templates                   3--5

  Restaurant URL                      `{restaurant-slug}.{your-domain}`

  Custom domains                      Not part of initial launch;
                                      possible future capability

  Customer app                        No native customer app required

  Customer ordering                   Browse-only; customer orders with
                                      restaurant staff

  Initial languages                   English, Kannada, Hindi, Tamil

  Initial pilot                       5--10 restaurants

  Pricing                             TBD; decide after pilot validation

  Free trial                          7 days

  Subscription plans                  One simple subscription initially

  Photography                         Restaurant-supplied images and
                                      on-site photography both available

  Image editing in Phase 1            Manual editing by the company team

  Automatic AI image enhancement      Phase 2

  Restaurant branches                 Single outlet per restaurant
                                      account in Phase 1; multi-branch
                                      support later

  Customization builder               Phase 2

  QR approach                         One permanent restaurant-level QR
                                      code in Phase 1

  QR persistence                      Existing QR continues to work when
                                      branding or template changes

  Branding controls                   Restaurant owner can manage
                                      branding settings

  Owner updates                       Owner can update basic information,
                                      prices, and availability

  Content-sensitive changes           Descriptions, ingredients, and
                                      photographs follow review/approval
                                      workflow

  Internal operations                 Internal admin dashboard and team
                                      accounts

  Restaurant management               Full restaurant dashboard with
                                      role-based permissions

  Content approval                    Company team prepares/reviews
                                      content; restaurant owner approves
                                      before publication

  Analytics                           All agreed basic menu analytics
                                      listed in Section 9
  -----------------------------------------------------------------------

------------------------------------------------------------------------

## 4. Target customers and launch strategy

### Initial geography

Launch in **Bengaluru**.

### Customer segments

The product is intended to support all restaurant types, including: -
restaurants and local eateries, - cafés, - juice, shake, and beverage
shops, - dessert shops, - fast-food outlets, - rolls, momos, and snack
outlets, - other dine-in and counter-service businesses.

Although the product supports all categories, the pilot should
deliberately include different types of outlets to test whether the
workflow works across varied menus.

### Pilot target

Recruit **5--10 restaurants** in Bengaluru.

The pilot should validate: - whether owners understand the value, -
whether they will provide accurate menu data, - whether they will pay
for setup/photography and a subscription, - whether customers scan and
browse the menu, - whether the menu is easy to maintain, - whether the
manual content workflow is operationally sustainable.

Do not assume pilot success or a specific conversion rate. Define
measurable thresholds with the founder before the pilot starts.

------------------------------------------------------------------------

## 5. Users, applications, and roles

The platform has three main experiences sharing a common backend.

### 5.1 Public menu website

Used by restaurant customers. It should: - load from the restaurant's
subdomain, - display the restaurant's branding, - show menu categories
and items, - support search and filters, - allow manual language
selection, - display item details, - work in a mobile browser without
app installation, - provide no ordering or payment flow in Phase 1.

Customers do not need accounts.

### 5.2 Restaurant dashboard

Used by restaurant owners and authorized staff.

Expected capabilities: - manage restaurant profile and branding, -
manage menu categories and items, - upload menu PDF/images for
extraction, - create and edit menu items manually, - review extracted
information, - manage prices and item availability, - submit content
changes for approval where required, - review and approve prepared menu
content and translations, - select/configure a menu template, - preview
the public menu, - access QR code, - view menu analytics, - manage
authorized staff accounts and permissions.

Role and permission details need to be designed. Do not assume every
staff member can publish or approve content.

### 5.3 Internal admin dashboard

Used by the platform owner and company team.

Expected capabilities: - create and manage restaurant accounts, - manage
restaurant onboarding, - manage internal team accounts and
permissions, - view and process uploaded source menus, - manage menu
extraction drafts, - manage photography/content work, - upload original
and edited images, - share previews with restaurant owners, - track
review and approval status, - manage translations and review status, -
publish approved menu content, - assist with restaurant menu updates, -
manage templates and platform-level settings, - view audit history and
operational status.

### 5.4 Initial role concepts

These are proposed role categories; exact permissions are TBD.

  -----------------------------------------------------------------------
  Role                                Purpose
  ----------------------------------- -----------------------------------
  Platform owner / super admin        Full platform administration

  Internal team member                Assigned restaurant, content,
                                      photography, or support work

  Restaurant owner                    Full control of their restaurant
                                      account and approvals

  Restaurant staff                    Restricted access based on
                                      owner-granted permissions

  Public customer                     Anonymous menu browsing
  -----------------------------------------------------------------------

Use server-side authorization for every protected action. Hiding a UI
control is not sufficient authorization.

------------------------------------------------------------------------

## 6. Restaurant onboarding and menu-content workflow

### 6.1 Onboarding flow

Proposed sequence:

1.  Create restaurant account.
2.  Collect restaurant name, slug, address/contact details, logo, cover
    image, description, and other branding details.
3.  Configure the initial template.
4.  Collect the existing menu as PDF/image or enter it manually.
5.  Run AI-assisted extraction to draft categories, item names, prices,
    and available descriptions.
6.  Internal team reviews and corrects extracted data.
7.  Collect missing item information from the restaurant.
8.  Capture or receive food photographs.
9.  Create/prepare item content and translations.
10. Share the preview with the restaurant owner.
11. Owner reviews and approves.
12. Publish the menu.
13. Generate/provide the permanent restaurant QR code.
14. Activate the 7-day trial/subscription workflow as agreed.

Exact sequencing, payment timing, and whether the public menu can be
previewed before subscription activation are TBD.

### 6.2 Menu source ingestion

Phase 1 supports: - PDF menu upload, - image menu upload, - manual
item/category entry.

AI may extract draft information from uploaded documents. Extraction
must preserve source values and expose uncertain or missing fields for
human review.

Do not automatically publish extracted information.

### 6.3 Menu item information --- Phase 1

Expected fields include:

  -----------------------------------------------------------------------
  Field                               Requirement
  ----------------------------------- -----------------------------------
  Item name                           Required

  Category                            Required

  Price                               Required

  Description                         Optional, but recommended

  Ingredients                         Collected and shown where
                                      supplied/verified

  Dietary classification              Veg, non-veg, egg, Jain where
                                      applicable and confirmed

  Allergen information                Where supplied and explicitly
                                      verified

  Portion information                 Where supplied

  Food photograph                     Primary approved image

  Availability                        Available/unavailable

  Display status                      Visible or hidden according to
                                      owner choice

  Language variants                   English, Kannada, Hindi, Tamil
  -----------------------------------------------------------------------

The exact schema and validation rules need to be finalized during domain
design.

### 6.4 Phase 1 excludes customization builders

Do not build interactive selection of: - sugar levels, - ice levels, -
toppings, - fillings, - sizes, - spice levels, - other configurable
variants.

These are planned for Phase 2.

------------------------------------------------------------------------

## 7. Photography and image operations

Photography is a key service component and must be represented in the
internal operations workflow.

### 7.1 Two supported photography intake paths

**Path A --- Restaurant supplies images** 1. Restaurant sends original
food photographs. 2. Internal team receives and organizes the source
images. 3. Team manually edits the images. 4. Team shares edited
previews with the restaurant. 5. Restaurant reviews and approves or
requests changes. 6. Approved images are uploaded to the menu. 7. Store
both original and approved edited versions.

**Path B --- On-site photography** 1. Team schedules a visit to the
restaurant. 2. Team photographs the actual menu items at the restaurant.
3. Team organizes and manually edits the photographs. 4. Team shares
edited previews with the restaurant. 5. Restaurant reviews and approves
or requests changes. 6. Approved images are uploaded to the menu. 7.
Store both original and approved edited versions.

Both paths use the same review/approval and publishing workflow.

### 7.2 Photography style and output

Confirmed: - Consistent hybrid photography style, adapting composition
to the dish while maintaining a consistent quality standard. - One
primary photograph per menu item in Phase 1. - Both original and edited
images retained. - Restaurant owns the photographs after payment.

The service agreement should clarify payment conditions, permitted
usage, delivery, source-file handling, and any outstanding rights
questions. Do not invent legal terms; obtain appropriate legal review.

### 7.3 Manual editing policy --- Phase 1

Image editing is performed by the company's team. The platform does not
automatically enhance images in Phase 1.

Manual editing may include: - lighting and exposure adjustment, - colour
correction, - cropping and framing, - background cleanup or replacement
where appropriate.

**Image integrity rules:** - Preserve the actual dish. - Do not add or
remove ingredients. - Do not artificially enlarge portions. - Do not
make the food look materially different from what the restaurant
serves. - Do not create synthetic substitute food photographs. - Do not
publish an edited image before restaurant approval.

### 7.4 Image asset lifecycle

Suggested states:

`received → editing → preview_ready → client_review → changes_requested / approved → published`

Track: - restaurant and menu-item association, - source image, - edited
preview, - approval status, - who uploaded/edited/approved, -
timestamps, - version history where practical.

### 7.5 Image storage

Store: 1. Original photograph. 2. Approved edited photograph. 3.
Thumbnail/optimized derivatives for fast delivery.

Use object storage and CDN delivery. Generate optimized formats such as
WebP/AVIF where supported, while preserving a suitable original/approved
master.

### 7.6 Phase 2 image capabilities

Not in Phase 1: - automatic AI image enhancement, - automatic AI
background replacement, - automated image-processing pipeline.

These can be evaluated in Phase 2 after the manual workflow is
validated. Any future AI editing must retain image-integrity constraints
and human review.

------------------------------------------------------------------------

## 8. Public digital menu experience

### 8.1 Restaurant homepage

Confirmed design direction: - branded visual landing page, - restaurant
logo, - cover/banner image, - featured items/sections, - restaurant
information, - clear path to browse menu categories.

### 8.2 Menu browsing

Confirmed: - configurable templates, - grid and list layouts depending
on template/configuration, - item search, - category browsing, -
filters, - featured sections.

Possible filter dimensions agreed in discovery: -
vegetarian/non-vegetarian, - category, - price range, - taste
preferences such as spicy or sweet.

Exact filter taxonomy and which filters apply to all restaurant types
are TBD.

### 8.3 Featured sections

Support sections such as: - bestsellers, - chef's recommendations, - new
arrivals, - today's specials, - combos and offers.

Restaurant owners should be able to configure which sections appear and
which items belong in them.

Do not claim an item is a bestseller based on analytics unless the owner
explicitly configures it or the product later defines a transparent
rule.

### 8.4 Menu item detail

Phase 1 item detail should display, where information is available: -
approved food photograph, - item name, - price, - description, -
ingredients, - dietary labels, - allergen information, - portion
information.

Customizable options are Phase 2.

### 8.5 Unavailable items

Owner chooses whether an unavailable item is: - hidden from the public
menu, or - visible with an unavailable status.

The UI should make the status clear and should not imply that an
unavailable item can be ordered.

### 8.6 Language handling

Phase 1 languages: - English, - Kannada, - Hindi, - Tamil.

Customer language selection is **manual through a visible language
selector**. Automatic browser-language detection is not part of the
confirmed requirement.

Translation workflow: 1. AI drafts translations. 2. Internal team
reviews translations. 3. Restaurant owner reviews and approves. 4.
Approved language versions are published.

Do not publish unreviewed machine translations as verified restaurant
content. Missing translations should have a defined fallback behavior;
this is TBD.

### 8.7 Ordering boundary

Phase 1 is browse-only: - no cart, - no checkout, - no online payment, -
no order submission, - no POS integration required.

Customers place orders with restaurant staff through the restaurant's
existing process.

------------------------------------------------------------------------

## 9. QR codes, URLs, and analytics

### 9.1 Restaurant URL

Each restaurant receives a subdomain:

`{restaurant-slug}.{your-domain}`

The final parent domain and slug rules are TBD.

### 9.2 QR code

Phase 1: - one permanent QR code per restaurant, - QR resolves to the
restaurant's stable public URL, - changing branding or templates must
not invalidate the QR, - restaurant can display the QR in multiple
places inside the outlet.

Table-specific QR codes are not part of Phase 1.

### 9.3 Branding controls

Restaurant owners can manage: - logo, - cover/banner image, - brand
colours, - font selection from supported choices, - menu template, -
restaurant description, - contact details, - address, - social media
links.

Implement safe constraints so branding controls cannot break layout,
readability, or accessibility.

### 9.4 Analytics

Restaurant dashboard should show: - total QR scans, - unique visitors, -
most-viewed dishes, - most-viewed categories, - language preferences, -
daily traffic, - weekly traffic, - monthly traffic.

Clarify definitions before implementation: - A QR scan may be measured
as a menu landing-page visit; the platform cannot reliably count a
camera scan that never opens the URL. - Define how unique visitors are
approximated, including privacy-conscious identifier and retention
policy. - Define whether item views count modal opens, detail-page
visits, or both. - Define time zone and reporting boundaries (likely
Asia/Kolkata). - Avoid collecting unnecessary personal data.

Analytics must be transparent and privacy-conscious. Exact retention,
consent, and privacy policy requirements need review.

------------------------------------------------------------------------

## 10. Subscription and commercial model

### 10.1 Revenue streams

Confirmed commercial direction: 1. Setup fee. 2. Simple recurring SaaS
subscription. 3. Optional photography packages priced according to menu
item count.

### 10.2 Trial and plan structure

-   7-day free trial.
-   One simple subscription initially.
-   Pricing is TBD and will be decided after pilot validation.
-   Do not hard-code prices in application logic.

### 10.3 Photography packages

Photography package tiers should be based on the number of menu items.
Exact item bands and prices are TBD.

The service can cover: - restaurant-supplied images edited by the
team, - on-site photography by the team.

Whether these have different prices, travel charges, editing limits, or
revision limits is TBD.

### 10.4 Billing capabilities

Phase 1 should be designed to support: - subscription status, - trial
start/end, - activation/expiry, - payment status, - setup/service
charges, - photography package records.

Payment gateway choice, automatic recurring billing, GST/invoicing
rules, cancellation/refund policy, and dunning process are TBD. Do not
assume these details.

------------------------------------------------------------------------

## 11. Phase 1 scope

The founder confirmed the proposed MVP feature list, with the important
adjustment that image enhancement is manual rather than automated.

### 11.1 Phase 1 functional scope

**Account and onboarding** - Restaurant registration/onboarding. -
Internal admin can create/manage restaurant accounts. - Email/password
authentication. - Roles and permissions for platform owner, internal
team, restaurant owner, and restaurant staff. - Single-outlet restaurant
account.

**Menu management** - PDF/image menu upload. - AI-assisted extraction of
menu data. - Manual menu/category/item creation. - Review and correction
of extracted fields. - Menu item descriptions and verified
ingredients. - Dietary labels, allergens, and portion information where
supplied. - Price and availability management. - Owner-controlled
hide/unavailable behavior.

**Photography/content operations** - Restaurant-supplied photo intake. -
On-site photography workflow. - Manual editing by company team. -
Preview sharing. - Client feedback/revision state. - Client approval. -
Original and approved edited image storage. - Upload approved image to
item. - No automatic AI image enhancement.

**Branding and templates** - 3--5 initial templates. - Restaurant logo,
banner, colours, supported font choices, description, contact/address,
social links. - Owner-managed branding. - Public preview.

**Translations** - English, Kannada, Hindi, Tamil. - AI draft
translation. - Internal team review. - Restaurant owner approval. -
Manual customer language selector.

**Public menu** - Restaurant-specific subdomain. - Branded visual
homepage. - Grid/list presentation. - Categories, search, filters,
featured sections. - Item detail view. - Mobile-friendly web
experience. - No customer account. - No ordering/payment flow.

**QR** - One permanent QR code per restaurant. - QR continues to work
after template/branding changes.

**Analytics** - Total QR landing-page visits/scans (define carefully). -
Unique visitors (privacy-conscious approximation). - Most-viewed
dishes. - Most-viewed categories. - Language preferences. -
Daily/weekly/monthly traffic.

**Subscription** - 7-day trial. - One simple plan. - Price configurable
and TBD. - Setup and photography service records.

**Platform operations** - Internal admin dashboard. - Team accounts and
role-based permissions. - Content and photography workflow tracking. -
Approval and publication controls. - Audit logs for important changes.

### 11.2 Explicit Phase 1 exclusions

Do not build: - automatic AI image enhancement, - automatic AI
background replacement, - AI-generated food images, - interactive
customization builder, - sugar/ice/topping/filling/size selection, -
multi-branch restaurant management, - table-specific QR codes, - online
ordering, - cart and checkout, - online payments for food orders, - POS
integration, - customer native mobile app, - loyalty/CRM, - advanced
marketing automation, - AR/3D food previews, - voice/chat menu
assistant, - complex enterprise analytics.

Subscription payment implementation details remain to be finalized; the
exclusion above concerns customer food ordering/payment.

------------------------------------------------------------------------

## 12. Phase 2 roadmap candidates

These are future candidates, not commitments to a delivery date.

1.  Automatic AI image enhancement with human approval.
2.  Automated background replacement, subject to image-integrity rules.
3.  Multi-branch restaurant accounts with shared or branch-specific
    menus.
4.  Visual customization options for drinks and food.
5.  Table-specific QR codes.
6.  Custom restaurant domains.
7.  More advanced analytics.
8.  AI menu assistant/chat/voice.
9.  Additional templates and branding controls.
10. More automation for content operations.

Prioritize these only after Phase 1 usage and pilot feedback.

------------------------------------------------------------------------

## 13. Proposed technology direction

The founder approved the following as the initial preferred stack, with
the ability to revise if implementation evidence justifies a change.

  -----------------------------------------------------------------------
  Layer                               Preferred technology
  ----------------------------------- -----------------------------------
  Frontend                            React + TypeScript

  Backend                             Go

  Database                            PostgreSQL

  Object storage                      Amazon S3

  CDN                                 Amazon CloudFront

  Hosting                             AWS

  Primary AWS region                  Mumbai (`ap-south-1`)

  AI                                  Vision-capable LLM API for menu
                                      extraction and translation drafts

  Cache                               Redis only when needed

  Authentication                      Email/password initially; Google
                                      login later

  Repository                          Monorepo

  Architecture                        Modular monolith initially
  -----------------------------------------------------------------------

Do not add Redis, queues, microservices, or other infrastructure without
a concrete requirement. The stack is a preferred direction, not a reason
to overcomplicate the MVP.

### 13.1 Architecture principles

-   Multi-tenant from the beginning.
-   Shared database initially.
-   Design for the possibility of isolating larger tenants later.
-   Use tenant-aware data access and consider PostgreSQL Row-Level
    Security as an additional isolation control.
-   Keep public menu delivery fast and mobile-friendly.
-   Use object storage/CDN for image delivery.
-   Keep internal admin, restaurant dashboard, and public menu
    independently deployable.
-   Keep backend modules separated by domain boundaries while operating
    as one deployable service initially.
-   Use background processing only where needed, such as document
    extraction or image derivative generation.
-   Make important content changes auditable.

### 13.2 Suggested monorepo structure

This is a starting proposal; revise after architecture review.

``` text
menu-content-studio/
├── apps/
│   ├── public-menu/
│   ├── restaurant-dashboard/
│   └── admin-dashboard/
├── services/
│   └── api/
├── packages/
│   ├── ui/
│   ├── shared-types/
│   └── validation/
├── infrastructure/
├── docs/
├── scripts/
├── docker-compose.yml
├── CLAUDE.md
└── README.md
```

The Go API can be organized internally into modules such as: -
identity/authentication, - tenant/restaurant management, -
menu/catalog, - media/photography, - content approval, - translations, -
publishing/public menu, - QR, - analytics, - subscriptions/billing, -
audit.

These are logical modules, not necessarily separate services.

------------------------------------------------------------------------

## 14. Data model --- initial domain concepts

This section proposes entities for architecture planning. It is not a
finalized database schema.

### Tenant and identity

-   `restaurants`
-   `users`
-   `restaurant_memberships`
-   `roles`
-   `permissions` or role-permission mapping
-   `sessions` / refresh-token records, depending on auth design

### Restaurant profile and branding

-   `restaurant_profiles`
-   `restaurant_branding`
-   `menu_templates`
-   `restaurant_domains` or slug/subdomain mapping

### Menu

-   `menus`
-   `menu_categories`
-   `menu_items`
-   `menu_item_translations`
-   `menu_item_dietary_labels`
-   `menu_item_ingredients`
-   `menu_item_allergens`
-   `menu_featured_sections`
-   `menu_featured_items`

### Media and photography

-   `media_assets`
-   `menu_item_media`
-   `photography_jobs`
-   `photography_job_items`
-   `media_reviews` / approval records
-   `media_versions`

### Content workflow

-   `content_change_requests`
-   `content_approvals`
-   `translation_reviews`
-   `publication_versions` or equivalent publishing history

### QR and analytics

-   `qr_codes`
-   `menu_sessions` or privacy-conscious visit records
-   `menu_events`
-   aggregated daily/weekly/monthly analytics tables or views

### Subscription and services

-   `subscriptions`
-   `trial_periods` or trial fields
-   `service_orders`
-   `photography_packages`
-   `payments` / payment records, depending on gateway design

### Audit

-   `audit_logs`

### Data isolation requirements

Every tenant-owned record must be scoped to the correct
restaurant/tenant. Enforce authorization and tenant scoping in the
backend and database strategy. Never trust a client-supplied restaurant
ID as proof of access.

For public menu requests, resolve the restaurant from the validated
host/subdomain and only expose published, public-safe fields.

------------------------------------------------------------------------

## 15. API and workflow planning

Exact endpoints are TBD. Design API contracts after domain modeling.

Likely API areas:

  -----------------------------------------------------------------------
  Area                                Responsibilities
  ----------------------------------- -----------------------------------
  Authentication                      Login, logout, password reset,
                                      session management

  Restaurant                          Profile, slug, branding, settings

  Memberships                         Invite/manage staff and roles

  Menu                                Menus, categories, items, prices,
                                      availability

  Import                              Upload PDF/image, start extraction,
                                      review extraction result

  Media                               Upload original, store edited
                                      preview, version, approve

  Content workflow                    Submit changes, request revisions,
                                      approve, reject

  Translation                         Generate draft, edit, review,
                                      approve

  Publishing                          Preview, publish, unpublish,
                                      publication history

  Public menu                         Resolve restaurant by host, fetch
                                      published menu

  QR                                  Generate/download permanent
                                      restaurant QR

  Analytics                           Event ingestion and reporting

  Subscription                        Trial, subscription status, service
                                      charges

  Admin                               Internal restaurant and workflow
                                      management
  -----------------------------------------------------------------------

### Important workflow state machines

**Menu item/content** - draft - internal_review - owner_review -
changes_requested - approved - published - archived

**Media** - received - editing - preview_ready - client_review -
changes_requested - approved - published

**Translation** - draft_generated - internal_review - owner_review -
changes_requested - approved - published

The final states and transitions should be modeled explicitly. Avoid
using loosely related booleans that allow contradictory states.

------------------------------------------------------------------------

## 16. Security, privacy, and reliability requirements

The founder agreed to include the following in the MVP:

-   role-based access control,
-   tenant data isolation,
-   secure image upload and validation,
-   database backups,
-   audit logs for important changes,
-   rate limiting,
-   HTTPS everywhere,
-   secure authentication and session management.

Additional implementation expectations: - Validate uploaded file types,
size, and content; do not trust filename or MIME type alone. - Use
private object storage for source/original files unless there is a clear
reason otherwise. - Serve only approved public derivatives through
controlled delivery. - Use signed upload/download URLs where
appropriate. - Keep secrets out of source control. - Apply
least-privilege AWS IAM policies. - Protect admin routes and privileged
actions. - Log important changes with actor, tenant, action, target, and
timestamp. - Avoid logging passwords, tokens, or unnecessary personal
data. - Backups must have a documented restore process; a backup that
has never been restore-tested is not enough. - Use database migrations
and safe deployment practices. - Define retention and deletion rules for
customer analytics and uploaded media.

Legal, privacy, data protection, GST, and contract requirements should
be reviewed for the Indian market. Do not claim compliance without
validation.

------------------------------------------------------------------------

## 17. Non-functional requirements

### Public menu performance

-   Mobile-first responsive layout.
-   Fast loading on ordinary mobile networks.
-   Optimized image derivatives and CDN caching.
-   Avoid downloading full-resolution originals to menu pages.
-   Good accessibility, readable contrast, and usable touch targets.
-   Graceful handling of missing translations or images.

### Availability and correctness

-   A restaurant's permanent QR should remain valid through
    branding/template changes.
-   Do not expose draft or unapproved content publicly.
-   Price and availability changes should propagate reliably.
-   Avoid stale public cache after important menu updates; define
    invalidation strategy.

### Maintainability

-   Typed frontend contracts.
-   Validated API inputs.
-   Database migrations.
-   Automated tests for tenant isolation and permissions.
-   Structured logs and error reporting.
-   Developer setup documentation.

------------------------------------------------------------------------

## 18. Analytics definitions to settle before implementation

The founder wants all of the following:

1.  Total QR scans.
2.  Unique visitors.
3.  Most-viewed dishes.
4.  Most-viewed categories.
5.  Language preferences.
6.  Daily, weekly, and monthly traffic.

Clarify these definitions with the founder: - "QR scan" should be
labeled accurately. The system can measure a QR landing-page visit, not
a camera scan that never opens the URL. - Decide how to estimate unique
visitors while minimizing personal data. - Define item view and category
view events. - Decide whether repeated views count. - Define time zone
(Asia/Kolkata is the likely reporting zone; confirm). - Define event
retention and aggregation. - Ensure analytics do not reveal individual
customer identities to restaurant owners.

------------------------------------------------------------------------

## 19. Pilot validation plan

### Pilot size

5--10 restaurants in Bengaluru.

### Suggested validation sequence

1.  Recruit outlets across different restaurant types.
2.  Complete onboarding manually with the internal team.
3.  Create and approve menu content.
4.  Publish branded menus and provide permanent QR codes.
5.  Place QR codes in multiple visible locations inside each restaurant.
6.  Observe whether customers scan and browse.
7.  Ask restaurant owners and staff about update workflow and
    operational friction.
8.  Review menu analytics.
9.  Test willingness to pay for setup, subscription, and photography
    separately.
10. Record feature requests but do not automatically add them to Phase
    1.

### Questions the pilot should answer

-   Do restaurant owners value a branded visual menu?
-   Which menu types benefit most?
-   Do customers browse item details?
-   Which languages are actually used?
-   Is one primary image per dish sufficient?
-   How much team time does onboarding require?
-   How many image-editing revisions are typical?
-   Do restaurants maintain prices and availability themselves?
-   Will restaurants pay a recurring subscription after the trial?
-   Which photography package structure is commercially viable?

Pricing is deliberately TBD until this validation is done.

------------------------------------------------------------------------

## 20. Development sequence --- proposed

This is a suggested implementation order, not a confirmed deadline.

### Stage 0 --- Product and technical design

-   Confirm product requirements.
-   Define roles and permission matrix.
-   Define tenant model and slug/subdomain strategy.
-   Define menu, media, and approval domain model.
-   Choose authentication and object-upload approach.
-   Define deployment environments and CI/CD.
-   Confirm analytics definitions.

### Stage 1 --- Platform foundation

-   Monorepo setup.
-   React applications and Go API skeleton.
-   PostgreSQL and migrations.
-   Authentication and authorization.
-   Restaurant tenant model.
-   Internal and restaurant dashboard shells.
-   Audit logging and baseline security.

### Stage 2 --- Restaurant and menu management

-   Restaurant profile and branding.
-   Templates.
-   Menu/category/item CRUD.
-   Manual item entry.
-   PDF/image upload.
-   AI-assisted extraction draft and review.
-   Price and availability management.

### Stage 3 --- Photography and content operations

-   Original image intake.
-   On-site photography job tracking.
-   Internal editing workflow.
-   Edited preview upload.
-   Owner review and revision request.
-   Approval and publication.
-   Original/approved image storage and derivatives.

### Stage 4 --- Public menu and QR

-   Restaurant subdomain resolution.
-   Branded public homepage.
-   Templates and responsive layouts.
-   Categories, search, filters, featured sections.
-   Item detail.
-   Language selector.
-   Permanent QR generation.
-   Published-content caching and invalidation.

### Stage 5 --- Translation, analytics, and commercial operations

-   AI translation drafts.
-   Internal review and owner approval.
-   Analytics event collection and reporting.
-   Seven-day trial state.
-   Configurable single subscription plan.
-   Setup and photography service records.
-   Billing integration after gateway and billing rules are approved.

### Stage 6 --- Pilot readiness

-   End-to-end tests.
-   Tenant-isolation tests.
-   Permission tests.
-   Upload security tests.
-   Performance checks.
-   Backup/restore test.
-   Operational runbooks.
-   Onboard first 5--10 restaurants.

------------------------------------------------------------------------

## 21. Testing and acceptance criteria

At minimum, build tests for:

### Tenant isolation

-   A restaurant owner cannot read another restaurant's draft or
    published management data.
-   A staff member can only access permitted restaurants and actions.
-   Public host resolution returns only the correct restaurant's
    published menu.
-   Client-supplied tenant IDs cannot bypass access checks.

### Content approval

-   Unapproved content cannot appear on the public menu.
-   Owner approval is recorded with actor and timestamp.
-   Changes requested return to the correct workflow state.
-   Approved publication does not accidentally expose unrelated draft
    fields.

### Photography

-   Original image is retained.
-   Edited preview can be shared for review.
-   Owner can approve or request changes.
-   Only approved image is used as the public item image.
-   Restaurant ownership and usage terms are recorded appropriately.

### Menu behavior

-   Price updates display correctly.
-   Availability behavior matches owner choice.
-   Hidden items do not appear publicly.
-   Unavailable items display the correct status when not hidden.
-   Search, filters, category navigation, and templates work on mobile.

### QR and domains

-   Permanent QR resolves to the correct restaurant.
-   Changing branding/template does not break QR.
-   Unknown or invalid slugs are handled safely.
-   Subdomain routing cannot expose another tenant's data.

### Analytics

-   Event definitions are consistent.
-   Repeated visits and unique visitor approximation follow documented
    rules.
-   Daily/weekly/monthly boundaries use the agreed time zone.
-   No unnecessary personal data is exposed.

------------------------------------------------------------------------

## 22. Open decisions / TBD register

Do not silently decide these. Bring them to the founder when they become
relevant.

### Branding and product

-   Final product/brand name.
-   Parent domain.
-   Restaurant slug rules and reserved slugs.
-   Exact 3--5 initial templates.
-   Supported font catalog and brand customization constraints.

### Menu and content

-   Whether restaurants can have multiple menus (e.g., breakfast/dinner)
    in Phase 1.
-   Exact dietary labels and allergen taxonomy.
-   Required vs optional item fields.
-   Translation fallback behavior.
-   Exact search/filter behavior for different restaurant types.
-   Whether item descriptions are required in all four languages before
    publication.

### Photography service

-   Photography package item-count bands and prices.
-   Whether restaurant-supplied and on-site photography have different
    charges.
-   Travel charges and geographic service limits.
-   Revision limits and turnaround targets.
-   Client preview delivery method.
-   Image retention/deletion policy.
-   Contract wording for image ownership after payment.

### Subscription and billing

-   Subscription price.
-   Setup fee.
-   Photography package prices.
-   Payment gateway.
-   Trial-to-paid conversion behavior.
-   Billing cadence and GST/invoice requirements.
-   Cancellation, refund, and failed-payment behavior.

### Technology

-   Exact AWS compute/deployment services.
-   Authentication implementation/library.
-   AI provider/model.
-   PDF extraction/OCR approach.
-   Queue/background-job technology, if needed.
-   Redis necessity.
-   CI/CD provider and deployment strategy.
-   Monitoring and error-reporting services.

### Security and privacy

-   Unique visitor definition and privacy mechanism.
-   Analytics retention.
-   Customer-facing privacy notice and consent requirements.
-   Media retention and deletion.
-   Backup retention and recovery objectives.
-   Data export/deletion processes.

### Operations

-   Internal team job assignment model.
-   Approval/revision SLA.
-   Restaurant staff invitation process.
-   Support process.
-   Photography scheduling and job tracking details.

------------------------------------------------------------------------

## 23. Explicit product guardrails

1.  **Do not turn Phase 1 into an ordering platform.** No cart,
    checkout, food-order payment, or POS integration.
2.  **Do not implement automated image enhancement in Phase 1.** Editing
    is performed manually by the team.
3.  **Do not use AI-generated food images.** Use real photographs
    supplied by the restaurant or captured on-site.
4.  **Do not publish unapproved content.**
5.  **Do not treat AI-extracted ingredients/allergens as verified.**
6.  **Do not add multi-branch management in Phase 1.**
7.  **Do not add customization builders in Phase 1.**
8.  **Do not build separate microservices prematurely.**
9.  **Do not hard-code pricing.**
10. **Do not invalidate QR codes when a restaurant changes branding or
    template.**
11. **Do not assume all restaurants need identical menu fields or
    filters.** Support optional fields and configurable presentation.
12. **Do not over-collect customer analytics data.**

------------------------------------------------------------------------

## 24. Product summary for a new Claude session

We are building **Menu Content Studio**, a multi-tenant SaaS product
launching in Bengaluru. It serves all restaurant types and gives each
restaurant an individually branded digital menu on its own subdomain.
Restaurants choose from 3--5 initial templates and manage their
branding.

Customers scan one permanent restaurant QR code, open the menu in a
mobile browser, select English/Kannada/Hindi/Tamil manually, browse
categories, search/filter items, view real food photographs and item
details, and then order with restaurant staff. There is no online
ordering or payment flow in Phase 1.

The platform includes a public menu, a restaurant owner dashboard, and
an internal admin dashboard. Restaurant owners and staff manage menu
data with role-based permissions. The company team handles onboarding,
menu extraction review, photography/content operations, and publication
workflow.

Menu information can be entered manually or drafted by AI from uploaded
menu PDFs/images. AI output must be reviewed. Translations are drafted
by AI, reviewed by the internal team, and approved by the restaurant
owner. Ingredient, dietary, and allergen information must be explicitly
confirmed by the restaurant.

Photography has two Phase 1 paths: restaurants can supply photos, or the
company's team can visit and photograph dishes. The team manually edits
images, shares previews, gets restaurant approval, and uploads approved
results. Keep both original and edited images. The restaurant owns the
photographs after payment. Automatic AI image enhancement is Phase 2
only.

Phase 1 includes restaurant onboarding, internal and restaurant
dashboards, menu management, manual entry, AI-assisted extraction,
manual photography editing and approval, branding/templates, four
languages, public menus, QR generation, search/filter/featured sections,
availability handling, basic analytics, and a seven-day trial. Start
with 5--10 pilot restaurants. Pricing is intentionally TBD and should be
decided after validation. One simple subscription plan initially, plus
setup and optional photography packages.

Preferred technology direction: React + TypeScript, Go, PostgreSQL, S3,
CloudFront, AWS Mumbai (`ap-south-1`), vision-capable LLM API for
extraction/translation drafts, Redis only if needed, email/password
initially, and a monorepo. Use a modular monolith initially. The
database is shared across tenants at first, with strong tenant isolation
and the possibility of isolating larger tenants later.

Claude should now help turn this discovery into a precise PRD,
permission matrix, domain model, API contract, architecture plan, and
implementation roadmap. Ask the founder before resolving material TBD
decisions. Keep confirmed decisions intact and keep Phase 1 lean.
