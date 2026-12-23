# 04 — Domain Model, State Machines and Permissions

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Legend:** **[C]** confirmed · **[R]** technical recommendation (implementation detail, not a founder decision).
**Built and planned:** this document describes the model of D-115 to D-180. The code has the earlier approval flow until Roles and one Save is built; §6.1 and §6.2 are the permissions in the code today, and §6A is what replaces them.

---

## 1. Modules and entity ownership

| Module | Owns |
|---|---|
| identity | User, Session, AuthToken, TotpFactor, RecoveryCode, LoginCode, UserPin (D-135) |
| authz | Capability (code registry), Role, RoleCapability, RestaurantRoleSwitch (D-115), InternalAccessPolicy, InternalRestaurantAssignment |
| tenancy | Restaurant, RestaurantProfile, Membership, InternalRoleAssignment, SlugHistory (old slugs redirect, never reused) |
| catalog | Menu, Category, Item (structure + fast-update fields), ItemPriceEntry, FeaturedSection (later) |
| content | ItemRevision, ReviewRequest, ReviewTarget and Approval (from Roles and one Save on only for the onboarding approval, D-143), ChangeRequest (proof of a change on request, D-144), DietaryConfirmation |
| branding | BrandingRevision, MenuTemplate |
| media | MediaAsset, MediaRendition |
| photography | PhotographyJob, PhotoTask, PhotoVersion, PhotoServiceRecord |
| publishing | Publication (baseline), PublicationItem, PublicSnapshot |
| qr | QrCode |
| billing | Plan, PlanFeature, RestaurantFeature, TrialRecord/Subscription |
| audit | AuditLog (domain events) |
| translation | Translation (of an item, a category name or a custom price label), platform vocabulary labels (thin release, D-53) |
| menuimport | MenuImport, ImportRow, AiRun (AI menu reader, D-137) |
| ordering | OrderSource, DiningTable, TableVisit, Order, OrderLine, CookingRequestChoice, WaiterCall (D-121 to D-127, D-146, D-147, D-152, D-158), VisitPhone (D-170, D-171); HomeOrder, Advance, RefundDue, OpeningHours (D-148 to D-151) |
| kitchen | KitchenSettings, Printer, PrintJob (D-128); bills use the same printers (D-159) |
| bills | BillSettings, Bill, BillLine, Payment, BillContact (D-129 to D-133), BillPrint (D-159), PackingCharge (D-153), Discount, BillRefund, CashCount (D-174, D-175), DeliveryUpload, DeliveryUploadRow, DeliveryDayTotal (D-134, D-154). Separate from `billing`, which is Menuly's own subscription |
| loyalty | JoinedCustomer, SpendEntry, Coupon, CouponSettings, OfferSend (D-177 to D-179) |
| messaging | OutboundMessage: WhatsApp codes, bills, coupons and offers (D-133, D-135, D-177, D-179) |
| later | analytics |

## 2. Glossary

- **Restaurant** — the tenant; one outlet. **[C]**
- **Capability** — a single permitted action checked by the backend. **[C]** D-07
- **Role** — a named set of capabilities: restaurant roles Owner, Manager, Staff; internal roles Platform Owner, Menuly Admin, Photographer, Support. **[C]** D-41, D-41a
- **Fast-update field** — price entries, availability, unavailable display mode, visibility of baseline items and categories and tax display; public through fast updates. **[C]** D-63, D-44, D-106
- **Offer** — a discount on an item: original price, offer price, optional validity dates; governed content; hidden automatically after it expires. **[C]** D-20. An offer is attached to one price entry by that entry's ID, not by its position **[R]**.
- **Dietary class and attributes** — veg, non-veg or egg; plus "Jain-friendly" and "Vegan" attributes set only on the confirmation of an Owner or Manager. **[C]** D-16, D-117
- **Governed content** — content kept in versions, each with who put it live or approved it: item name, description, ingredients, dietary/allergen information, portion, photographs, translations, branding. **[C]** D-116, D-143, D-144
- **Canonical language** — English; Kannada, Hindi and Tamil are translations of it. **[C]** D-17
- **Outdated translation** — an approved translation whose own English text (name, description, ingredients, portion) changed; a price, offer, dietary or allergen change does not count. It is saved again or confirmed before publication, and English is shown meanwhile. **[C]** D-17, D-18, D-111
- **Platform Owner / Menuly Admin / Photographer / Support** — internal roles (D-41, D-41a, D-50).
- **Paid-lapse grace** — 7 days after a paid subscription lapses during which the menu stays live and the owner is notified; then the menu pauses. **[C]** D-04
- **Revision** — an immutable-once-saved version of governed content, identified by ID and content hash.
- **Onboarding** — the time before the restaurant's first publication **[C]**.
- **Onboarding approval** — an Owner's or Manager's recorded approval of the menu the team prepared; it puts the menu live. **[C]** D-143
- **Change request** — the recorded proof that the restaurant asked for a change by the team after onboarding: who asked, how, when, and a screenshot or call note. **[C]** D-144
- **Dietary confirmation** — an Owner's or Manager's recorded confirmation of the dietary and allergen details of one exact version, whoever entered them: given in the app, or by phone or WhatsApp and recorded by the team with who, how and when. **[C]** D-117
- **Role switch** — one of seven on/off settings of a restaurant that give or take a permission of a fixed role. **[C]** D-115
- **Cancel setting** — who may cancel an ordered item at a restaurant: (a), (b) or (c). **[C]** D-126
- **Table visit** — the time from a table's first accepted order (a PIN entered, or an order by staff) until its bill is paid; it holds the orders and the phones of that table. **[C]** D-170
- **Table PIN** — the 4-digit number one phone shows with its waiting first order; staff read it at the table and enter it. **[C]** D-170
- **Connected phone** — a phone let in by its PIN or by the main phone's Yes. **[C]** D-171
- **Main phone** — the one connected phone of a visit that answers "Allow this phone?" and makes the shared bill. **[C]** D-171, D-172
- **Counter access** — a switch on one staff member that allows edits of orders, bills, payments, refunds, discounts and coupons. **[C]** D-176
- **Corrected bill** — the bill with the next number that replaces a cancelled one. **[C]** D-174
- **Joined customer** — a phone number at one restaurant that agreed to the bill, coupons and offers on WhatsApp. **[C]** D-178
- **Saved spend** — what a joined customer's paid table bills add up to since the last coupon, at one restaurant. **[C]** D-177
- **Order** — what one phone or one staff member sent at one time. At a table its lines join the table's bill; a takeaway order without a table has its own bill. **[C]** D-121, D-126, D-148, D-152
- **Order source** — where an order comes from: table, takeaway (phone call **[C]**), home, counter (**[C]**), or an outside platform. A row of platform data, so a new app needs no change to the tables. **[C]** D-158
- **Outside order number** — the number an outside platform gave the order; unique per restaurant and source. **[C]** D-158
- **Home order** — takeaway ordered on the online menu without a table, with an advance. **[C]** D-148, D-149
- **Refund due** — an advance the restaurant has to send back itself; listed until an Owner, a Manager or someone with Counter access marks it done. **[C]** D-151, D-176
- **Bill** — the frozen, numbered document for a visit, or for one part of a split. **[C]** D-129, D-131
- **Delivery order** — an order from Swiggy, Zomato, Zaaroz or another app, uploaded or typed in; a sales record only, never in the kitchen and never billed by Menuly. **[C]** D-134, D-154
- **Day total** — one typed amount per app and day, used only while no order of that app is saved for that day. **[C]** D-154
- **Published baseline** — what the last publication froze: the first publication, a menu upload, or a Save on a live menu. **[C]** D-62
- **Public snapshot** — the public document rendered from one baseline plus current fast-update fields.

## 3. Core relationships

```mermaid
erDiagram
  RESTAURANT ||--o{ MEMBERSHIP : has
  USER ||--o{ MEMBERSHIP : holds
  ROLE ||--o{ MEMBERSHIP : grants
  ROLE ||--o{ ROLE_CAPABILITY : contains
  RESTAURANT ||--o{ MENU : has
  MENU ||--o{ CATEGORY : contains
  CATEGORY ||--o{ ITEM : contains
  ITEM ||--|{ ITEM_PRICE_ENTRY : "priced by (unless on request)"
  ITEM ||--o{ ITEM_REVISION : versions
  ITEM ||--o| ITEM_REVISION : approved_revision
  RESTAURANT ||--o{ BRANDING_REVISION : versions
  RESTAURANT ||--o{ PHOTOGRAPHY_JOB : has
  PHOTOGRAPHY_JOB ||--o{ PHOTO_TASK : contains
  PHOTO_TASK }o--|| ITEM : for
  PHOTO_TASK ||--o{ PHOTO_VERSION : iterations
  PHOTO_VERSION }o--|| MEDIA_ASSET : source
  PHOTO_VERSION }o--o| MEDIA_ASSET : edited_master
  MEDIA_ASSET ||--o{ MEDIA_RENDITION : renditions
  RESTAURANT ||--o{ CHANGE_REQUEST : "asks the team by"
  CHANGE_REQUEST ||--o{ ITEM_REVISION : "proof for"
  RESTAURANT ||--o{ REVIEW_REQUEST : "approves at onboarding"
  REVIEW_REQUEST ||--o{ REVIEW_TARGET : includes
  REVIEW_TARGET ||--o| APPROVAL : decided_by
  RESTAURANT ||--o{ PUBLICATION : baselines
  PUBLICATION ||--o{ PUBLICATION_ITEM : freezes
  PUBLICATION ||--o{ PUBLIC_SNAPSHOT : renders
  RESTAURANT ||--o| PUBLIC_SNAPSHOT : current
  RESTAURANT ||--|| QR_CODE : has
  RESTAURANT ||--o{ DINING_TABLE : has
  DINING_TABLE ||--o{ TABLE_VISIT : "opened as"
  TABLE_VISIT ||--o{ VISIT_PHONE : connects
  RESTAURANT ||--o{ JOINED_CUSTOMER : "coupons for"
  JOINED_CUSTOMER ||--o{ COUPON : earns
  COUPON |o--o| BILL : "used on"
  TABLE_VISIT ||--o{ ORDER : collects
  ORDER ||--|{ ORDER_LINE : contains
  TABLE_VISIT ||--o{ WAITER_CALL : raises
  TABLE_VISIT ||--o{ BILL : "billed by (one, or one per part)"
  BILL ||--|{ BILL_LINE : freezes
  BILL ||--o{ PAYMENT : "marked paid by"
  BILL ||--o| BILL_CONTACT : "sent to (30 days)"
  RESTAURANT ||--o{ DELIVERY_UPLOAD : uploads
  ORDER_SOURCE ||--o{ ORDER : "comes from"
  ORDER ||--o| HOME_ORDER : "from home"
  HOME_ORDER ||--o| ADVANCE : "paid ahead"
  ADVANCE ||--o| REFUND : "sent back"
  ORDER ||--o{ BILL : "takeaway without a table"
```

## 4. Key modelling decisions

1. **Item = identity + structure + fast-update fields.** `menu_items` holds category, order, availability, unavailable display rule, visibility, `price_mode` (`listed` | `on_request`), and pointers to the latest **approved** revision. Price entries live in `menu_item_price_entries` (1..N). **[C]** D-14
2. **Governed content in revisions.** Each revision has a content hash (SHA-256 of its canonical JSON). Approvals and confirmations reference revision ID + hash. Editing creates a new revision; an approval or confirmation of changed details never carries over. **[C]** D-117, D-143
3. **Approved ≠ public.** `approved_revision_id` on the item names the latest version allowed to go live. What is public is decided only by the current **baseline** (`publication_items` rows freeze revision, photo version and price-display data). On a live menu one Save writes both in one step; before the first publication nothing is public. **[C]** D-62, D-116, D-143
4. **Fast updates use the baseline.** A public snapshot = render(current baseline, current fast-update fields of items in that baseline). **[C]** D-63
5. **Allergen state has three explicit values**: `contains`, `none_confirmed`, `not_provided` (default). Codes only with `contains`. **[C]** D-16
6. **Branding is revisioned** like item content (`branding_revisions`) and goes live by the same rules. **[C]** D-116, D-143, D-144
7. **Diet and allergens have their own gate:** an Owner's or Manager's confirmation. Without it the other fields may go public and the unconfirmed details show as "not provided". **[C]** D-117
8. **Photo renditions are released at publish.** Approved renditions stay private until a baseline includes that photo version. **[R]** implementing D-62
9. **Capabilities, not roles, in code.** **[C]** D-07
10. **Every tenant row carries `restaurant_id`.**
11. **An order line freezes what was ordered:** item, name, price entry label and price at the moment the server accepts it. Later menu changes do not touch it. **[C]**
12. **Sending is safe to repeat.** The phone or tablet gives each order its own ID before sending, so a retry after a lost connection finds the order it already made. **[C]** implementing D-127
13. **A bill is frozen.** It stores its own copy of names, prices, tax details and the restaurant's numbers. Its number is taken from a per-restaurant counter in the same transaction. **[C]** implementing D-131
14. **A diner has no account.** A phone gets a random key for the visit it joined; the key ends with the visit. The phone number is a separate row that can be deleted without touching the bill, a joined customer included. **[C]** implementing D-132, D-178

## 5. State machines

Transitions not listed are rejected by the service layer. Each transition writes a domain event (doc 09).

### 5.1 Item revision (governed content)

```mermaid
stateDiagram-v2
  [*] --> draft: the team or the AI menu reader prepares it
  [*] --> approved: an Owner or Manager saves
  [*] --> approved: the team saves a change on request, with its proof
  draft --> approved: an Owner or Manager publishes or accepts the draft
  draft --> awaiting_approval: the team sends the onboarding menu
  awaiting_approval --> approved: an Owner or Manager approves
  awaiting_approval --> changes_requested: an Owner or Manager comments
  changes_requested --> discarded: the team's next version replaces it
  awaiting_approval --> discarded: withdrawn, or replaced by a Save
  draft --> discarded: withdrawn
  approved --> superseded: a newer version of the same item is approved
```

The state names are those of the database **[C]**. A saved revision is never edited. On a live menu `approved` and the new baseline are written together, so an Owner's or Manager's Save is live at once (D-116). After onboarding the team's save needs a change request (D-144); it is refused without one. **Dietary confirmation** is separate from the state: `needed → confirmed` by an Owner or Manager, in the app or recorded by the team with who, how and when (D-117); their own Save confirms the details they set in it **[C]**.

There is no `published` state: a revision is published when the current baseline references it.

### 5.2 Branding revision
Same states and rules as 5.1, without the dietary confirmation.

### 5.3 Onboarding approval and changes on request
- **Onboarding approval (D-143):** `draft → sent → approved | changes_requested → sent` for the whole menu. The approval by an Owner or Manager is the first publication, in one step. No other approval is asked from the restaurant. Requests that are open when Roles and one Save is released stay open for a restaurant in onboarding.
- **Change request (D-144):** recorded once and never edited: who asked, how, when, and a screenshot or call note. One request can cover several changes **[C]**. The changes made under it are told to the Owner after the save.
- **Hide and pause** by the team need no change request (D-144) and are told to the Owner **[C]**.

### 5.4 Photography job **[C]** D-66, D-99
`requested → scheduled (on_site) → in_progress → in_review → completed`; non-completed → `cancelled`. Intake `restaurant_supplied`, `on_site` or `ai_generated` (the team creates AI images with an outside tool for items without an original photo).

### 5.5 Photo task
`awaiting_source → received → editing → preview_ready → approved | changes_requested (→ editing)`; who approves follows §5.1 (D-116, D-143, D-144); `approved → editing` for a replacement; `awaiting_source | received → cancelled`.

### 5.6 Publication (baseline) and public snapshot
- A baseline comes from the first publication, from a published menu upload, or from a Save on a live menu (the current baseline plus that change **[C]**).
- Baseline: `building → active | failed`; an `active` baseline becomes `superseded` when a newer one activates; rollback makes a superseded baseline `active` again (recorded as a new activation event). Rows are never edited.
- Public snapshot: created `live`; becomes `replaced` when a newer one goes live. Never edited.

### 5.7 Restaurant
`onboarding → active (first successful publication) → paused ⇄ active`; `active | paused → churned` (manual, Menuly Admin) `→ active` (reactivation by a Menuly Admin). When paused (e.g. after trial expiry), the QR and subdomain show a neutral paused page, the restaurant dashboard is read-only, and data and photos are kept; reactivation restores the latest public snapshot without rebuilding **[C]** D-04. The pause is automatic (trial end at day 30, or end of the paid-lapse grace); after the recovery period the restaurant stays `paused` and restaurant users lose dashboard access (sessions revoked; login shows a paused notice); a Menuly Admin can reactivate it, which restores access **[C]** D-04. No destructive transition exists in Phase 1 (D-31). `churned` is set only manually by a Menuly Admin, with a reason, when a restaurant leaves; it behaves like `paused` after the recovery period (neutral paused page, no restaurant dashboard access, data kept), and a Menuly Admin can reactivate (`churned → active`) **[C]** D-31. Pilot restaurants follow the same rule: the menu pauses at day 30 unless a subscription is recorded **[C]** D-04, D-93. At a restaurant that takes orders the automatic pause runs at 05:00 India time, the first one after the period ends **[C]**, and staff can finish open bills while the rest is read-only **[C]** D-04.

### 5.8 Trial and subscription **[C]** D-05, D-04
`not_started → trialing` at the first successful publication (30 days, never restarted, **no extensions**) `→ trial_ended` automatically at day 30 (menu paused, dashboard read-only) `→ active` on a recorded subscription within or after the 30-day recovery period. After the recovery period the state stays `trial_ended` (menu paused, no restaurant dashboard access, D-04); a Menuly Admin can reactivate on subscription. Paid subscription: `active → grace` when the paid period lapses (7 days, menu live, owner notices) `→ lapsed` (menu paused, dashboard read-only; same recovery rules) `→ active` on renewal. Payments are recorded manually (D-39). **[C]** D-04

### 5.9 Translation (thin release, D-53)
`draft → approved` by the same rules as the menu text: an Owner's or Manager's Save, the onboarding approval, or a change on request (D-120). A person checks every AI translation (D-145). An edit returns a translation to `draft`; approved text is never changed, a new row replaces it. `draft` rows can be `discarded`. A change of a subject's own English text, by a Save, an approval or a category rename, makes an approved translation `outdated` in the same transaction; a price, offer, dietary, allergen or order change does not (D-111). Going back to the earlier wording does not approve it again: "Still correct" or a new translation does, and the old one becomes `superseded`. Only an `approved` translation written for the current English of a subject still on the menu can be published. **[C]** D-17. Drafts are prepared by the team, entered by an Owner or Manager, or kept from a printed menu by the AI menu reader (D-137); AI drafts never auto-publish. An unapproved or outdated translation is never published; the item shows English in that language **[C]** D-18.

### 5.10 Menu import (D-137)
`uploaded → reading → ready → applied | discarded`; `reading → failed → reading` (try again). Each row is `pending → accepted | rejected`; an accepted row creates one item, once. In the team's upload the items wait for the onboarding approval, or go live under a change request after onboarding; in the restaurant's own upload they go live when the Owner or Manager publishes (D-116, D-143, D-144). Pages count towards the restaurant's daily limit when they are sent to the provider.

### 5.11 Table visit and its phones **[C]** implementing D-121, D-122, D-170 to D-172
**Visit:** `open → bill_made → closed`: when the last bill is paid, the visit closes in the same step, so the table is free; `open → closed` when nothing was ordered or everything was cancelled. It starts when a PIN is entered or staff enter an order by hand. `bill_made → open` when the bill is cancelled without a corrected one **[R]**. A corrected bill keeps the visit's state. Undo paid changes only the bill: a closed visit stays closed, so the next visit at the table is not touched (§5.14). At most one visit per table is not closed. New orders are refused from `bill_made` on; with the split, for the phone whose part is made. Closing a visit disconnects all its phones.

**Phone:** `browsing → waiting_for_pin` with its first order, when the table has no main phone, or `browsing → asking_main_phone` when it has one.
- `waiting_for_pin → connected` when staff enter its PIN for that table. When the table has no main phone, it becomes the main phone.
- `waiting_for_pin → asking_main_phone` when another phone becomes the main phone first; its PIN stops working.
- `asking_main_phone → connected` on Yes; `→ refused` on No, and the order is dropped; `→ waiting_for_pin` with a new PIN after 30 seconds without an answer. A late Yes still counts until the PIN is entered **[R]**.
- `waiting_for_pin → expired` after 15 minutes; the "Call the staff" button shows after 5.
- `connected → removed` by staff; `connected → ended` when the visit closes. A refused, expired or removed phone may start again with a new order **[R]**.

**Main phone:** exactly one while any phone is connected through a PIN or a Yes. Staff choose another at any time, or it hands over itself; when it is removed and nobody is chosen, the phone that joined next follows. When no phone is connected, the next one needs a PIN.

**Moving and joining (D-175):** an open visit moves to a free table with its orders and phones; or two open visits become one, whose main phone is that of the table that stays **[R]**.

### 5.12 Order line
- A phone's first order starts at `waiting_for_table` while the phone waits for its PIN or the main phone. The PIN moves it to `in_kitchen`, whatever the route setting. A Yes moves it to `in_kitchen`, or with staff first to `waiting_for_staff`. A No or 15 minutes `→ cancelled`; it was never in the kitchen (D-170, D-171).
- Every later order: staff first: `waiting_for_staff → confirmed → in_kitchen → being_made → ready → served`. Straight to the kitchen: starts at `in_kitchen`.
- Any state before the bill `→ cancelled`, with the name and a reason, by whom the restaurant's cancel setting allows (D-126): (a) Staff, Manager, Owner; (b) Manager, Owner; (c) Staff until `being_made`, then Manager and Owner. Counter access counts as a Manager in all three (D-176). A restaurant with printed tickets only has no screen to tap, so its line becomes `being_made` when the printer fetches the ticket **[C]**.
- Each line is eat-in or takeaway; splitting a quantity makes two lines (D-147). Staff can change the mark until `being_made` **[C]**.
- A home order's lines start at `waiting_for_staff` and follow §5.17; the order is on no screen and sounds no alert before the reference number is sent. When a home order ends without cooking, its lines become `cancelled` with that reason; they become `in_kitchen` only from `accepted`. A counter or phone-call order entered by staff starts at `confirmed` with staff first, otherwise at `in_kitchen` **[C]**.
- On the device only, never on the server: `not_sent → sending → sent`; `not_sent` sends by itself for 5 minutes, then asks (D-127).

### 5.13 Waiter call (D-124)
Only from a connected phone (D-171). The "Call the staff" button of a phone that waits for its PIN is separate: it marks that waiting phone on the live orders page **[R]**. `calling → on_my_way` (someone tapped) ; it also ends when the visit closes. The alert repeats while `calling`.

### 5.14 Bill (D-129 to D-131, D-172 to D-174)
- Made by the main phone, by each phone for its own part of a split, or by staff.
- `made → paid` by staff, in two steps, with UPI, card or cash, or in parts that add up to the total.
- `paid → made` (undo paid) by an Owner, a Manager or Counter access, with a reason. The number stays. The bill is on the list of unpaid bills, also when its visit is closed.
- `made | paid → cancelled` by the same people, with a reason: the number stays used. A correction makes the new bill with the next number in the same step.
- A refund does not change the state: the bill stays `paid` and shows what was given back **[R]**.
- A takeaway order without a table gets one bill of its own. In a split, one bill per part; the visit closes when every part is paid.

### 5.15 Print job (D-128, D-159)
`queued → fetched → printed | failed → queued` (try again, marked as a copy; a bill says "Duplicate") **[C]**. A bill printed from the browser has no print job, only a record of the print.

### 5.16 WhatsApp message (D-133, D-135)
`queued → sent → delivered | failed`. A failed login code offers the email code; a failed bill is shown to staff **[C]**.

### 5.17 Home order (D-148 to D-151) **[C]** for the state names
- `waiting_for_payment → waiting_for_staff` when the customer enters the UPI reference number. Not sent by closing time `→ expired`: no alert, no refund, and the name and number are deleted **[C]**.
- `waiting_for_staff → accepted | new_time_asked | rejected | payment_not_found | cancelled` (by the customer). Accepting, and asking for a new time, both record that staff saw the money.
- `new_time_asked → accepted` when the customer agrees on the page or staff record their yes; `→ cancelled` when the customer refuses, or staff cannot reach them. After 10 minutes staff are alerted to call.
- `accepted → in_kitchen`: at once for "as soon as possible", or the restaurant's number of minutes before pickup, or sooner by staff. Then `being_made → ready → collected | not_collected`.
- `accepted | in_kitchen → cancelled` by the customer until cooking starts: the first line is `being_made`, or the ticket was fetched where there is no kitchen screen. The restaurant can cancel an accepted order by its cancel setting (D-126) until the bill. Rejecting, and cancelling when a new time got no yes, belong to accepting orders and do not depend on that setting.
- At closing time `waiting_for_staff` and `new_time_asked` `→ rejected` automatically.
- **Refund due** (the whole advance): every `rejected`; every `cancelled` from `waiting_for_staff` on. **None:** `payment_not_found`, `not_collected`, `expired`. If the restaurant cancels only some items and the advance is more than what is left, the difference is due **[C]**.

### 5.18 Refund (D-151)
`due → done`, by an Owner, a Manager or Counter access, after a second confirmation, with the name and time (D-173, D-176). `due → not_found`, in the same way, only when staff had never checked the money **[C]**. Menuly sends no money.

### 5.19 Delivery upload (D-154) **[C]** for the state names
`uploaded → reading → ready → saved | discarded`; `reading → failed → reading`. A row is new, already saved (skipped), or changed (staff decide). Saving writes the orders, removes that day's typed total of the app, and deletes the file, all from one confirmed list.

### 5.20 Coupon and joined customer (D-177 to D-179) **[C]** for the rules, **[R]** for the state names
- **Customer:** `entered → joined` with the first paid bill **[R]**; `entered → deleted` when the visit ends without one **[R]**. `joined → stopped` (no more coupons and offers messages); `joined | stopped → deleted` when they ask to leave or after 12 months without a visit.
- **Coupon:** `active → used` when a bill with it is made; `used → active` when that bill is cancelled without a corrected one **[R]**; `active → expired` at its end date; `active → withdrawn` by an Owner, a Manager or Counter access, or when the spend behind it is taken back.
- **Saved spend** is the sum of entries: a paid bill adds one; undo paid, a cancelled bill or a refund adds a negative one. Reaching the target makes a coupon and starts the count again. The sum may be below zero after a used coupon.
- **Offer:** `draft → sending → sent`, or `stopped_at_limit` when the month's number is used up.

## 6. Permission matrix (**[C]** D-41, D-41a)

**This section is the permission set in the code today.** A test compares its two tables with the code, so they change together with the code in Roles and one Save. The confirmed model that replaces them is §6A.

Capabilities are checked individually; the tables show the predefined sets. Confirmed by D-41: Owner and Manager have the same full restaurant access, including pricing, members, approval of all governed content and publishing approval; **Staff update availability (and the unavailable display rule) and prices**, and cannot publish, approve or edit governed content; Menuly Admin publishes **only after approval** by the Owner or a Manager or on their behalf with evidence (D-101), and cannot bypass it. Confirmed by D-41a: four internal roles with narrow scopes for Photographer and Support. Cells marked **[R]** are technical recommendations inside that model.

### 6.1 Internal roles **[C]** D-41a, D-50

| Capability | Platform Owner | Menuly Admin | Photographer | Support |
|---|:-:|:-:|:-:|:-:|
| Access all restaurants (D-08) | ✓ | ✓ | assigned jobs only | ✓ (read) |
| Create restaurants, set their kind (D-105) and assignee (D-40, **[R]**), invite owners | ✓ | ✓ | ✗ | ✗ |
| Create and change slugs (D-02) | ✓ | ✓ | ✗ | ✗ |
| Edit a restaurant's contact details, address and maps link (basic fields, D-44, D-101) | ✓ | ✓ | ✗ | ✗ |
| Manage internal users, roles, 2FA resets and recovery (D-50) | ✓ | ✗ | ✗ | ✗ |
| Templates, vocabularies, plans, platform settings | ✓ | [R] not granted | ✗ | ✗ |
| Edit item drafts, categories, structure | ✓ | ✓ | ✗ | ✗ |
| Update prices/availability on a restaurant's request (audited) | ✓ | ✓ | ✗ | ✓ |
| Prepare branding drafts | ✓ | ✓ | ✗ | ✗ |
| Fast updates on a restaurant: unavailable display rule (including hide), item and category visibility, tax display (D-44, D-101, D-106) | ✓ | ✓ | ✗ | ✗ |
| Manage a restaurant's members (invite, change roles, remove; never the Owner, D-41, D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve governed content on a restaurant's behalf, including dietary and allergen data, and approve or request changes on reviews, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve their own edit without a separate approval; dietary and allergen data with evidence (D-101 (h), D-109) | ✓ | ✗ | ✗ | ✗ |
| Approve translations in restaurant-selected languages on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve branding on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Approve photos, including AI-generated images, on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Set "Jain-friendly" / "Vegan" attributes on a restaurant's behalf, with evidence (D-101) | ✓ | ✓ | ✗ | ✗ |
| Select the languages the restaurant will approve, on its behalf (D-51, D-101) | ✓ | ✓ | ✗ | ✗ |
| Upload restaurant-supplied photos and record usage-rights evidence on a restaurant's behalf (D-22, D-101) | ✓ | ✓ | ✗ | ✗ |
| Photography jobs; upload sources, edited versions and AI-generated images (D-99); integrity checklist | ✓ | ✓ | ✓ (assigned jobs) | ✗ |
| Review content and translations (D-41) | ✓ | ✓ | ✗ | ✗ |
| Create/send review requests | ✓ | ✓ | ✗ | ✗ |
| Record external Owner or Manager approvals with evidence (D-12) | ✓ | ✓ | ✗ | ✗ |
| Approve translations in languages the restaurant did not select (D-51) | ✓ | ✓ | ✗ | ✗ |
| **Publish / roll back** — only approved content (D-13, D-41, D-101) | ✓ | ✓ | ✗ | ✗ |
| Pause and reactivate a menu (D-04, D-101) | ✓ | ✓ | ✗ | ✗ |
| Transfer restaurant ownership, with evidence (D-41) | ✓ | ✓ | ✗ | ✗ |
| Trial dates, service, payment and rights records (D-22, D-39) | ✓ | ✓ | ✗ | read |
| Record a founder-approved D-22 exception | ✓ (founder approval evidence required) | records only, with founder approval evidence | ✗ | ✗ |
| View audit log | ✓ | ✓ | ✗ | ✓ |

**[C]** (code mapping; D-101 decides the parts marked with it). The Platform Owner holds every capability of this table; the Menuly Admin holds every row except the Platform Owner's four (internal users and 2FA resets, platform settings, approving their own edit). Internal work on a restaurant has its own capabilities (named `restaurants.*`): the Platform Owner and Menuly Admin can make every change and fast update an Owner or Manager can make to a restaurant's details, but hold no restaurant-role capability, so every approval they give on a restaurant's behalf is its own capability, requires the evidence of the restaurant's agreement, and publication stays approval-gated (D-13, D-41; D-101), except that a Platform Owner's own edit needs no separate approval and a Menuly Admin's own edit is approved by the Owner or a Manager, in the app (D-101). Ownership transfer is held by the Platform Owner and Menuly Admin (D-101). Support holds only price and availability updates among these (D-41a). A row has one capability, except these rows, which have one capability per action because the actions differ in who holds them or in read versus write: internal users and 2FA resets, publish and roll back, content and translation review, price and availability on request, the three fast updates (unavailable rule, visibility, tax display), photo upload and rights evidence, billing records view and manage, photography job and version upload, and pause and reactivate (both held by the Platform Owner and Menuly Admin). Each approval-on-behalf row (governed content and reviews, translations, branding, photos, Jain-friendly and Vegan attributes) and member management is its own capability; the Owner changes only through ownership transfer. The Menuly Admin's pause and reactivation are built in T11. The automatic pause (D-04) is performed by the worker, not by a role. Photographer and Support never publish, approve, or edit governed content; Photographer never changes prices.

### 6.2 Restaurant roles

| Capability | Owner | Manager | Staff |
|---|:-:|:-:|:-:|
| View dashboard, menu, preview | ✓ | ✓ | ✓ |
| Update availability | ✓ | ✓ | ✓ |
| Unavailable display rule (fast update, D-44) | ✓ | ✓ | ✓ |
| Update price entries and price on request | ✓ | ✓ | ✓ (D-41) |
| Tax display setting and the restaurant's unavailable default (fast update, D-44, D-107) | ✓ | ✓ | ✗ |
| Hide or show categories and items already in the published baseline (fast update, D-44, D-106; emergency path D-94) | ✓ | ✓ | ✗ (**[C]** categories D-106, items D-94) |
| Reorder items/categories, manage categories | ✓ | ✓ | ✗ |
| Create items (structure) | ✓ | ✓ | ✗ |
| Edit governed content (incl. offers, D-20): "Save as Draft" / submit for approval | ✓ | ✓ | ✗ |
| "Save Changes & Approve"; approve/request changes on reviews | ✓ | ✓ | ✗ |
| Select the languages the restaurant will approve (D-51) | ✓ | ✓ | ✗ |
| Approve translations in restaurant-selected languages | ✓ | ✓ | ✗ |
| Edit branding drafts | ✓ | ✓ | ✗ |
| Approve branding | ✓ | ✓ | ✗ |
| Upload restaurant-supplied photos | ✓ | ✓ | ✗ |
| Approve photos, including AI-generated images (D-99) | ✓ | ✓ | ✗ |
| See photo source tags, the "AI image" badge and the list of items without an original photo (D-99) | ✓ | ✓ | ✓ |
| Confirm usage rights for restaurant-supplied photos, with evidence (D-22) | ✓ | ✓ | ✗ |
| Set "Jain-friendly" / "Vegan" attributes (approval of governed content, D-16) | ✓ | ✓ | ✗ |
| Choose dashboard UI language (English / Kannada, D-28): a per-user setting of every signed-in user, internal users included, not a capability (D-101) | ✓ | ✓ | ✓ |
| Download QR | ✓ | ✓ | ✓ |
| Manage members (invite, change roles, remove; never the Owner, D-41) | ✓ | ✓ | ✗ |
| Edit contact details, address and maps link (basic fields, D-44) | ✓ | ✓ | ✗ |
| View trial/subscription status | ✓ | ✓ | ✗ |
| View restaurant audit history | ✓ | ✓ | ✗ |
| Publish | — | — | — (internal only, D-13) |

The dashboard UI languages are English, Kannada, Hindi and Tamil (D-28). The row above names the two that are built; the row and the test that quotes it change in Four languages.

While a restaurant is paused after trial expiry or after a paid lapse's grace, every restaurant role is read-only (D-04). After the recovery period ends, or when the restaurant is `churned`, restaurant users have no dashboard access (D-04 and D-31). The Owner receives a daily email digest of the price changes made by anyone else (Staff, Managers and the Menuly team: Support, Menuly Admin, Platform Owner), only on days with such changes (D-41).

Invariants: exactly one Owner per restaurant; a Manager cannot remove, demote or replace the Owner; ownership transfer is an internal action by a Platform Owner or Menuly Admin (capability `members.ownership_transfer`), with evidence of at most 2,000 characters **[R]**, audited; the former Owner becomes a Manager and the restaurant keeps exactly one Owner (D-41, D-101); an Owner cannot remove their own role.

## 6A. Permissions from Roles and one Save on (**[C]** D-115 to D-117, D-120, D-126, D-143, D-144)

**Restaurant roles**

| What | Owner | Manager | Staff |
|---|:-:|:-:|:-:|
| See the dashboard, the menu and the preview | ✓ | ✓ | ✓ |
| Mark dishes sold out; change prices | ✓ | ✓ | ✓ (switches) |
| Edit the menu, photos, translations and branding with one Save, live at once; upload a menu and publish it (D-116) | ✓ | ✓ | ✗ |
| Approve the menu the team prepared (D-143) | ✓ | ✓ | ✗ |
| Confirm dietary and allergen details (D-117) | ✓ | ✓ | ✗ |
| Pick the menu languages (D-120) | ✓ | ✓ | ✗ |
| Tables, where orders go, kitchen; takeaway from home on or off, opening hours, minutes before pickup **[C]** | ✓ | ✓ | ✗ |
| Advance percentage and packing charge **[C]** | ✓ | ✓ (switch) | ✗ |
| Restaurant, bill and tax details | ✓ | ✓ (switch) | ✗ |
| Enter a table PIN, choose or remove phones, move and join tables **[R]**; take, confirm and accept orders, takeaway included; answer calls; pause takeaway from home **[C]** | ✓ | ✓ | ✓ (switches) |
| Make bills, print them (D-159) and mark them paid; upload or type in delivery orders (D-154) **[C]** | ✓ | ✓ | ✓ (switches) |
| The day's sales | ✓ | ✓ | by switch |
| Members (never the Owner) | ✓ | ✓ (switch) | ✗ |
| Cancel an ordered item (D-126) | ✓ | ✓ | by the cancel setting, or Counter access |
| Cancel or correct a bill, undo paid, refund (takeaway refunds included), discount (D-173, D-174, D-176) | ✓ | ✓ | only with Counter access |
| Coupons and their settings; send offers **[R]** (D-177, D-179) | ✓ | ✓ | only with Counter access |
| Cash count **[R]** (D-175) | ✓ | ✓ | only with Counter access |
| Give or take Counter access (D-176) | ✓ | ✓ | ✗ |
| Switch coupons and offers on or off **[R]** (D-179) | ✓ | ✓ | ✗ |
| Change the Owner | — | — | — (Menuly only, D-101) |
| Role switches (D-115) | ✓ | ✗ | ✗ |
| The cancel setting (D-126) | ✓ | ✗ | ✗ |
| How often the report of changes comes (D-118) | ✓ | ✗ | ✗ |

**The seven switches (D-115).** Managers: invite and remove members; change restaurant and bill details. Staff: change prices; mark dishes sold out; take and confirm orders; make bills and mark them paid; see the day's sales. All are on at the start, except the day's sales for Staff. A switch only turns its cells on or off; it never gives a role something outside this list **[C]**. **Counter access** is not one of the seven: it belongs to one person, is off at the start **[R]**, and works also where the Staff switch for orders or bills is off **[R]** (D-176). The kitchen screen is used with a Staff account **[C]**.

**Internal roles**

| What | Platform Owner | Menuly Admin | Photographer | Support |
|---|:-:|:-:|:-:|:-:|
| Prepare the menu at onboarding and send it for approval (D-143) | ✓ | ✓ | ✗ | ✗ |
| Change menu, photos, branding or translations after onboarding, with proof (D-144) | ✓ | ✓ | ✗ | ✗ |
| Change prices and availability after onboarding, with proof (D-144) | ✓ | ✓ | ✗ | ✓ |
| Hide an item, pause a menu, without a request (D-144) | ✓ | ✓ | ✗ | ✗ |
| Reactivate (D-04); roll back with proof **[C]** | ✓ | ✓ | ✗ | ✗ |
| Confirm dietary or allergen details in their own name | ✗ | ✗ | ✗ | ✗ |
| Record an Owner's or Manager's confirmation given by phone or WhatsApp (D-117) | ✓ | ✓ | ✗ | ✗ |
| Set the menu languages: at onboarding, later with proof (D-101 (c), D-144) **[C]** | ✓ | ✓ | ✗ | ✗ |
| Role switches of a restaurant (D-115) | ✓ | ✗ | ✗ | ✗ |
| The cancel setting: at onboarding only (D-126) | ✓ | ✓ | ✗ | ✗ |
| Restaurant setup, where orders go (D-122), takeaway and packing settings at onboarding (D-148, D-153) **[C]**, AI menu reader (D-137) | ✓ | ✓ | ✗ | ✗ |
| Reset a forgotten PIN or give a one-time code after calling back (D-135) **[C]** | ✓ | ✓ | ✗ | ✗ |
| Plans, features per restaurant (D-138) **[C]** | ✓ | ✗ | ✗ | ✗ |
| A restaurant's subscription price (D-138) | ✓ | ✗ | ✗ | ✗ |

Every other row of §6.1 and §6.2 stays (among them hide and show, photo rights, contact details, QR download, trial status and audit history), except approval on a restaurant's behalf, recording outside approvals of other content than dietary details, "publish is internal only", and choosing who approves a language, which end.

**A diner's phone** holds no role. Its key reaches one visit of one table. Before it is connected: read the menu, send one first order, and call the staff after 5 minutes. Connected: send orders, call the waiter, see and pay the bill. The main phone also allows other phones, hands over, and makes the bill (D-170 to D-172) **[C]**. For takeaway from home the key reaches one order: follow it, answer a new time, cancel it, see its bill **[C]**.

## 7. Domain invariants (tested)

1. Every tenant row's `restaurant_id` equals its parent's.
2. `approved_revision_id` references an `approved` revision of the same item.
3. A public snapshot contains only content referenced by its baseline; no draft, waiting, sent-back, or approved-but-not-in-baseline revision ever appears.
4. A fast-update render never changes governed fields relative to its baseline.
5. Hidden and archived categories, hidden and archived items, and `hide`-when-unavailable items are absent from the public snapshot.
6. `allergen_state = not_provided` is never rendered as "none"; codes exist only with `contains`.
7. Every approved version records how it was allowed to go live, with person, time and hash: an Owner's or Manager's Save or Publish (D-116), their onboarding approval (D-143), or a team member's save with a change request that has who asked, how, when, and a screenshot or note (D-144). Dietary and allergen values are public only with an Owner's or Manager's confirmation of that exact version; one recorded by the team names who confirmed, how and when (D-117). AI never creates a confirmation (D-137).
8. Published images are only renditions of photo versions referenced by some baseline.
9. `first_published_at` is set once and never changes; trial end = `first_published_at + plan.trial_days`.
10. One QR code per restaurant with `revoked_at IS NULL`; codes are never reassigned.
11. Audit rows are never updated or deleted by the application.
12. No capability check is written as a role-name comparison (lint rule).
13. A slug is unique across current and retired slugs; a retired slug is never assigned again (D-02).
14. An item has at most six price entries; `price_mode = on_request` has none (D-43).
15. A photo version is published only if its payment and usage-rights requirements are met, or a founder-approved exception is recorded (D-22).
16. A public snapshot never contains a translation that is not approved or is outdated (D-17, D-18).
17. Staff never hold a capability to edit governed content, manage members or change settings, whatever the switches say, except the coupon settings with Counter access (D-176); Photographer and Support hold no publish, approval or governed-content capability (D-41a, D-115). A Manager never changes the Owner, a role switch or the cancel setting.
18. Before the first publication nothing is public without an Owner's or Manager's Publish or approval (D-116, D-143). After it, every change by the team has a change request and a notice to the Owner; only hiding an item and pausing a menu need no request (D-144).
19. An offer appears in a public snapshot only if it is in the baseline and the render time is inside its validity window; an offer price is above ₹0 (D-20, D-43) and below the original price **[R]**. An offer references its price entry by ID; a fast update changes entries in place and keeps their IDs, and an offer whose entry was removed or whose price is no longer above the offer price is not rendered and is flagged for review **[R]**.
20. A paused restaurant's public snapshot is the paused page and carries `noindex`; menus are never paused manually by restaurant roles (D-04, D-34).
21. No restaurant user holds a dashboard session for a restaurant whose recovery period has ended or that is `churned` (D-04, D-31).
22. A restaurant user with a second step (PIN, or enrolled TOTP) has no session with access to restaurant endpoints before it is verified (D-135).
23. Every photo version has a source (`restaurant_original`, `menuly_original` or `ai_generated`); the public snapshot never carries it, so no AI label appears on the public menu (D-99).
24. An `ai_generated` photo version is submitted only with its AI integrity checklist complete: matches the dish description, no ingredient the dish does not contain, closely resembles the actual dish (D-99).
25. An Owner invitation never makes a second Owner: it is refused when an active Owner exists, when it is sent and again when it is accepted (the accept takes the restaurant's member lock; the unique index is the last guard, never the one that fires). At most one Owner invitation is pending per restaurant.

26. A diner's phone reads and changes only the visit it is connected to or its own home order, and nothing after it was removed or the visit closed; IDs from the request never reach another table or restaurant (D-121).
27. No order line of a phone that was never connected to the visit reaches the kitchen or a bill, at any restaurant; the lines of a phone removed later stay (D-171). A phone connects only by its own PIN, entered by a signed-in restaurant user for that table, or by the main phone's Yes (D-170, D-171).
28. One order ID from a device creates at most one order (D-127).
29. A bill holds every line of its visit that is not cancelled, each line once, across all parts of a split; the parts add up to the visit's total in paise (D-129).
30. Bill numbers of a restaurant are unique and in order within their series, a cancelled bill and a bill that is unpaid again keep their number, and a bill's content never changes. A restore starts a new series (D-131).
31. A bill has the tax lines of the restaurant's tax type at the time it was made: none for composition and not registered (D-131).
32. A diner's phone number at a table is stored only with agreement; a takeaway customer's name and number only for that order and its bill. Except for a joined customer (item 47) they are deleted 30 days after the bill or the end of the order (cancelled, rejected, "Payment not found" or "Not collected") (D-132).
33. A delivery order never has a bill number, an alert or a kitchen state (D-134).
34. A feature that is off for a restaurant is refused by the server (D-138).
35. A cancelled order line has a reason and is on no bill. Cancelled by staff, it also has their name, and the cancel setting allowed them at that moment (D-126), except when a home order is rejected or got no yes to a new time. A home order's lines can also be cancelled by the customer or by closing time (D-151).
36. Ordering cannot be on while the menu's tax display is `not_specified` (D-131).
37. No more pages than the restaurant's daily limit are sent to the AI provider in one India-time day: 30 for menus (D-137), and 20 for delivery orders (D-154).
38. No home order reaches the kitchen before staff accepted it with its payment, whatever the route setting (D-149), nor while a changed time has no yes (D-150).
39. Every home order that was sent and has ended has one outcome for its advance: counted on the bill (a difference may be refunded), kept, due as a refund, or not found (D-151). A gateway can be added as one more way to confirm an advance (D-155).
40. An outside order number exists once per restaurant and source (D-158).
41. An app's sales of a day come from its saved orders or from its typed total, never both; cancelled orders count in neither (D-154).
42. The ids of a dish and of a price entry never change when it is edited, and are never given to another one (D-158).
43. Printing never changes a bill or its number. Every print of a bill after the first says "Duplicate", and every print of a cancelled bill says "Cancelled" (D-159).
44. A visit has at most one main phone, and it is connected (D-171).
45. Undo paid, a refund, a discount, a corrected or cancelled bill and a coupon change have a name, a time and a reason, and were made by an Owner, a Manager or someone with Counter access at that moment (D-176). A coupon change by the system (used, expired, withdrawn with its spend) names its cause.
46. The payments of a paid bill, with an advance counted on it, add up to its total, and refunds never exceed what was paid (D-174). A bill has at most one coupon, and a coupon is on at most one bill that is not cancelled (D-177).
47. Saved spend, coupons and offers belong to one restaurant. A joined number is deleted when the customer asks or after 12 months without a visit (D-177, D-178). A number from takeaway from home or the counter never joins by that.
48. No coupon or offer message goes to a number that did not join or has stopped, and no offer beyond the plan's monthly number (D-178, D-179).

## 8. Domain events
The authoritative event catalogue is [`09-pilot-observability-plan.md`](09-pilot-observability-plan.md) §4.
