# Status

The only place that records status; every other file links here. Decisions and gate results are in the [decision register](07-decision-register.md), tasks in the [roadmap](06-implementation-plan.md).

## Finished (code merged to `main`)

- Documents
- Accounts and domain, completed on 2026-12-20
- Project setup
- Server setup, provisioned on 2026-12-14; the cost check (V1) passed the same day
- Core platform
- Login and roles
- Restaurants and teams
- Menu editing
- Approvals
- Menu translations (Kannada, Hindi and Tamil), merged on 2026-12-22 (pull request 29)

## Current task

**Phase 2 plan:** written, with the founder's answers to every open question. It waits for the founder's approval and the merge of its pull request. Nothing of phase 2 is built.

**Next, after approval:** AI menu reader, the team's menu upload (Session 2), and Roles and one Save (Session 1), side by side. Each task needs the founder's go-ahead.

## Phase 2 task list

A working version to try by **10 January 2027**: realistic, but without a spare day. The first restaurant on **Thursday 28 January 2027**: 24 January is not realistic ("Why not 24 January" below). Dates and sizes are estimates and count on a start on 24 December. A size is in working days of one session, with its review. Two sessions run every day: **Session 1** builds the menu side, **Session 2** the ordering side.

**How to try anything:** merge the task, start the server, approve *Deploy*, then open the address below on your phone or laptop. "Test restaurant" means a restaurant of the kind `test` that you create in the admin dashboard.

### By 10 January: a working version to try

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 24–26 Dec | 2 | **AI menu reader** (the team's menu upload) | The Menuly team uploads a photo or PDF of a printed menu, checks the draft with the doubtful fields highlighted, and corrects it | Sarvam AI account and key, five real menus, the daily page limit (24 Dec); Roles and one Save for the last step, adding dishes. It also builds the safe file upload that Photos uses later | 3 | In the admin dashboard, upload a real printed menu, compare the draft with the paper, correct it and add it to the test restaurant. You also get a list of the mistakes found on the five menus |
| 24–26 Dec | 1 | **Roles and one Save** | Owners and Managers change anything and press one Save, with no review by Menuly. An Owner or Manager approves the menu the team prepared. After that the team needs proof of the restaurant's request before it can save, and the Owner is told. The Owner switches what each role may do. **Also:** a small test page for the Pay with UPI button | Your approval of this plan | 3 | As the Owner, change a dish and press Save. As Menuly, send a prepared menu and approve it as the Owner; then try a change without proof (refused) and with it, and read the Owner's notice. For UPI: open the test page on each phone, type a UPI ID and ₹1, press Pay with UPI, and note which payment app opens and whether the amount is filled in |
| 27 Dec | 1 | **Four languages** | Everyone uses both dashboards, the login screens and the emails in English, Kannada, Hindi or Tamil | Roles and one Save | 1 | Switch the language on the login screen and on a few pages; ask for a password reset and read the email |
| 28–29 Dec | 1 | **Photos** (uploads only) | The restaurant or the team adds dish photos, by the same rules as the menu | Roles and one Save; AI menu reader (file upload) | 2 | Take a photo of a dish on your phone, upload it as the Owner and see it on the dish |
| 27–29 Dec | 2 | **Tables and ordering: tables and the staff side** | The team or the Owner sets up tables, each with its own QR code. Staff open a table, take an order by hand, confirm it and answer a waiter call. The restaurant sets who may cancel an ordered item | Roles and one Save | 3 | Create three tables, open one, enter an order on a phone signed in as Staff, cancel one item with a reason, then try cancelling under "Staff" and "Manager and Owner only". Orders and calls from a diner are test ones until 5 January |
| 30–31 Dec | 1 | **Branding and menu designs** (first design) | The restaurant gets its logo, colours and the first menu design | Photos; your screenshots of the first design (28 Dec) | 1.5 | Set a logo and colours and look at the preview |
| 31 Dec – 2 Jan | 1 | **Publishing** | The menu goes live when an Owner or Manager publishes or approves it; after that every Save is live at once. Menuly can hide an item, pause the menu, or go back to an earlier version on request | Branding and menu designs | 2.5 | Approve the test restaurant's menu as the Owner, change a dish and, as Staff, a price, and see both change within a minute |
| 30–31 Dec | 2 | **Kitchen screen** | The kitchen sees each order on a screen in its own language and marks it ready | Tables and the staff side | 1.5 | Open the kitchen screen on a tablet, enter an order on another phone and watch it arrive. Mark a dish as being made: Staff can no longer cancel it, a Manager can |
| 31 Dec – 3 Jan | 2 | **Bills and payments**, then **Split bill** | Staff make a numbered bill. The diner sees it, downloads it or presses Pay with UPI; staff mark it paid. An Owner or Manager can cancel a wrong bill. With the split on, each phone pays for its own dishes | Tables and the staff side; the CA's advice, one UPI ID and two or three phones (30 Dec) | 3.5 | Make a bill for a table, scan the code staff show to open it on another phone, press Pay with UPI with a small real amount, mark it paid. Turn the split on, enter orders as "Phone 1" and "Phone 2", and compare the two bills |
| 3–4 Jan | 1 | **Public menu and QR** | A customer scans the restaurant's QR and reads the menu in four languages | Publishing | 2 | Scan the test restaurant's QR with an Android phone and an iPhone; switch the language |
| 4 Jan | 2 | **Delivery orders** | Staff enter Swiggy and Zomato orders by hand; they count in the day's sales | Bills and payments | 1 | Enter one Swiggy order and check the day's total |
| 5–7 Jan | 1 | **Ordering on the diner's phone** | A diner scans the table's QR, picks dishes, adds a cooking request, sends the order and calls the waiter | Public menu and QR; the staff side; Kitchen screen; Bills and payments | 3 | Sit at a test table and do one full meal: order, call the waiter, ask for the bill, pay |
| 5–7 Jan | 2 | **Phone login** if Meta is ready, otherwise its email-code part and fixes | Restaurant users sign in with their phone number and a code, with an optional PIN | Roles and one Save; WhatsApp setup with Meta (started by 26 Dec) | 3 | Invite your own second number as Staff, sign in, set a PIN, sign in again |
| 8–10 Jan | 1 and 2 | **Try everything** | One full order works from scan to paid bill at a test restaurant | All of the above | 3 | Run a mock service with two phones and a tablet; each problem goes on one list |

### After 10 January: ready for a real restaurant

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 11–12 Jan | 1 | **Restaurant's own menu upload** | An Owner or Manager uploads a photo or PDF of their menu, checks and corrects what the AI read, and publishes it without Menuly. They can write their own translations | AI menu reader; Publishing | 2 | As the Owner of a new test restaurant, photograph a menu with your phone, correct the draft, publish it and open the public menu |
| 13–14 Jan | 1 | **Offline ordering** | An order waits on the phone or tablet when the internet drops and sends itself within 5 minutes; later the phone asks first | Ordering on the diner's phone | 2 | Turn on flight mode, send an order, turn it off after one minute, then try again after six |
| 15 Jan | 1 | **Second menu design** | The restaurant chooses between two designs | Your screenshots of the second design (10 Jan) | 1 | Switch the design and look at the menu |
| 16 Jan | 1 | **Owner report** | The Owner gets a daily or weekly report of what others changed | Roles and one Save; Publishing | 1 | Change a dish as the Manager and read the Owner's report the next morning |
| 11–12 Jan | 2 | **Kitchen printing** | Orders print as tickets in the kitchen's language | Kitchen screen; a test printer with Server Direct Print (5 Jan) | 2 | Print one ticket in Kannada and one in Tamil |
| 13–14 Jan | 2 | **WhatsApp bills** | A diner who agrees gets the bill as a link on WhatsApp | Bills and payments; WhatsApp setup with Meta; for a restaurant that serves alcohol, Meta's rule checked first | 2 | Give your own number at billing and open the link |
| 15–18 Jan | 2 | **Subscription plans**, and Phone login if it is not done | Menuly offers a QR menu plan and a plan with ordering and switches features per restaurant; a Platform Owner changes prices | Bills and payments; Ordering on the diner's phone; your plans and prices (10 Jan) | 1, plus 2 to 3 for Phone login | Move the test restaurant to the QR menu plan and see ordering disappear |
| 17–18 Jan | 1 | **Monitoring** | The team is warned when something fails, ordering, printing and messages included | The working version | 2 | Watch a test alarm reach your phone |
| 19 Jan | 1 | **On-site photo shoots** | The team plans a shoot and assigns a photographer | Photos | 1 | Plan a shoot and open it as the photographer |
| 20–22 Jan | 1 | **Testing and rehearsal** | Nothing new: the real server is tested under load, with a restore and failures | Everything above | 3 | Read the results; a failed target comes to you |
| 20–22 Jan | 2 | **Wording fixes** | Kannada, Hindi and Tamil read naturally | Native speakers (17 Jan) | 1 to 3 | The native speakers read the screens |
| 23–25 Jan | 1 and 2 | **Launch checks** and fixes | The first restaurant can open | Testing and rehearsal | 3 | Go through the launch checklist and sign it |
| 26–27 Jan | 1 and 2 | Spare days | — | — | 2 | — |
| 28 Jan | — | **First restaurant opens** | Real diners order | Launch checks | — | Eat there |

### Why not 24 January

- The new menu rules and the restaurant's own upload add about three days of work.
- 24 January is a Sunday, when support is closed. 25 January is the last day of the launch checks, and 26 January is Republic Day.
- 28 January leaves two spare days. Without them the date moves with the first delay.

### What does not fit by 10 January

- **Not in the 10 January version:** the restaurant's own menu upload and translations (the team does both until then), offline ordering, printed kitchen tickets, bills on WhatsApp, the second menu design, on-site photo shoots, subscription plans, monitoring, the rehearsal and the launch.
- **The Owner report** had no place in the timeline. It is on 16 January, because the working version does not need it.
- **Phone login** fits only if Meta is ready by 5 January. Until then restaurant users sign in with email and password.
- **The phone number box** on the bill appears together with WhatsApp bills, since the number has no other use.
- **There is no spare day inside 24 December to 7 January.** The only buffer is the three days of trying everything. The likeliest to run late are Roles and one Save, AI menu reader, Publishing, and Bills and payments. Delivery orders moves first, then the split bill.
- **The first ten days are for trying, not for real diners:** the restore test, the load test and the native speakers' check come later. If the CA's advice is not there by 30 December, the bill is built for trying only and is corrected before the first restaurant.

### Limits to expect

- The AI menu reader makes mistakes, most likely with prices, Kannada names and the English draft. A person must compare every dish with the paper.
- Where the kitchen has only printed tickets, "cooking has started" means that the printer took the ticket.
- A waiting order sends itself only while the menu page is open. If the diner closes the page, it asks when they open it again.
- The Pay with UPI button may be blocked on some phones. The counter stays the fallback. Menuly cannot see whether a payment arrived, so staff check it and mark the bill paid.
- Backups are kept for 14 days, so a deleted phone number leaves the last backup up to 14 days later.

## Production

- Release `45d576d` (menu translations included), deployed on 2026-12-22.
- The server is stopped until it is needed. The founder starts it before each deploy or test. It runs all the time once restaurants are onboarded.
- No restaurant uses it yet, and no Savings Plan is bought.
- Two Platform Owners are enrolled.

## Founder still has to do

| By | What | What waits for it |
|---|---|---|
| 24 Dec | Approve this plan and merge its pull request | Every phase 2 task |
| 24 Dec | Open a Sarvam AI account and add credit; check in its terms whether uploaded menus are stored or used for training. Put the key in the server's parameter store, and save it as a network secret for `api.sarvam.ai` in the cloud environment, so the sessions can test with it. Never paste the key into chat or the repository | AI menu reader |
| 24 Dec | Five real printed menus as photos or PDFs, at least two in Kannada | AI menu reader |
| 24 Dec | The daily page limit per restaurant. *Suggested:* 30 pages | AI menu reader |
| 26 Dec | Start the WhatsApp setup with Meta: business account, phone number, payment in rupees, business verification. Ask whether a business without a registered company is accepted, and whether one number may send bills for many restaurants | Phone login, WhatsApp bills |
| 28 Dec | Screenshots of the first menu design (the second by 10 Jan) | Branding and menu designs, Second menu design |
| 30 Dec | A CA's advice on the three bill types, the bill format, numbering, corrections and the tax rate | Bills and payments |
| 30 Dec | One restaurant's UPI ID and two or three phones, an iPhone included | The UPI button test |
| 5 Jan | A test printer; the seller confirms "Server Direct Print" | Kitchen printing |
| 10 Jan | Subscription plans: what each includes, and prices | Subscription plans |
| 17 Jan | Native speakers for Kannada, Hindi and Tamil | Wording fixes |
| Before the first restaurant | Short advice on keeping phone numbers | Launch checks |
| Every day | Merge both sessions' work and read two short reports | The next day's tasks |

## Open questions

None. New questions found while building are added here and brought to the founder.

## Task names

Code comments, migrations, old commits and some documents use the short codes. A task's plan, while it is open, is `docs/plans/<plan file>`.

| Code | Name | Plan file |
|---|---|---|
| T0 | Documents | `documents.md` |
| T1 | Accounts and domain | `accounts-and-domain.md` |
| T2 | Project setup | `project-setup.md` |
| T3 | Server setup | `server-setup.md` |
| T4 | Core platform | `core-platform.md` |
| T5 | Login and roles | `login-and-roles.md` |
| T6 | Restaurants and teams | `restaurants-and-teams.md` |
| T7 | Menu editing | `menu-editing.md` |
| T8 | Approvals | `approvals.md` |
| T8a | Menu translations | `menu-translations.md` |
| T9 | Photos | `photos.md` |
| T10 | Branding and menu designs | `branding-and-menu-designs.md` |
| T11 | Publishing | `publishing.md` |
| T12 | Public menu and QR | `public-menu-and-qr.md` |
| T13 | Monitoring | `monitoring.md` |
| T14 | Testing and rehearsal | `testing-and-rehearsal.md` |
| T15 | Launch checks | `launch-checks.md` |
| — | Phase 2 plan | no plan file: this page and doc 06 §1 |
| — | Roles and one Save | `roles-and-one-save.md` |
| — | Four languages | `four-languages.md` |
| — | AI menu reader | `ai-menu-reader.md` |
| — | Tables and ordering | `tables-and-ordering.md` |
| — | Kitchen screen | `kitchen-screen.md` |
| — | Bills and payments | `bills-and-payments.md` |
| — | Split bill | `split-bill.md` |
| — | Delivery orders | `delivery-orders.md` |
| — | Ordering on the diner's phone | `ordering-on-the-diners-phone.md` |
| — | Phone login | `phone-login.md` |
| — | Restaurant's own menu upload | `restaurant-menu-upload.md` |
| — | Offline ordering | `offline-ordering.md` |
| — | Second menu design | `second-menu-design.md` |
| — | Owner report | `owner-report.md` |
| — | Kitchen printing | `kitchen-printing.md` |
| — | WhatsApp bills | `whatsapp-bills.md` |
| — | On-site photo shoots | `on-site-photo-shoots.md` |
| — | Subscription plans | `subscription-plans.md` |
| — | Wording fixes | `wording-fixes.md` |

Phases of a task: Plan, Build, Review and close.
