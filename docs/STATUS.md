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

**Phase 2 plan:** approved by the founder on 2026-12-23 (D-160). It waits for the merge of its pull request. Nothing of phase 2 is built.

**Next, after the merge:** AI menu reader, the team's menu upload (Session 2), and Roles and one Save (Session 1), side by side. Each task needs the founder's go-ahead.

## Phase 2 task list

A working version to try by **10 January 2027**: realistic, but without a spare day in either session and with half a day less for trying everything. The first restaurant opens on **Monday 1 February 2027**. Dates and sizes are estimates and count on a start on 24 December. A size is in working days of one session, with its review. Two sessions run every day: **Session 1** builds the menu side, **Session 2** the ordering side.

**How to try anything:** merge the task, start the server, approve *Deploy*, then open the address below on your phone or laptop. "Test restaurant" means a restaurant of the kind `test` that you create in the admin dashboard.

### By 10 January: a working version to try

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 24–27 Dec | 2 | **AI menu reader** (the team's menu upload) | The Menuly team uploads a photo or PDF of a printed menu, ticks the languages this menu needs, checks the draft with the doubtful fields highlighted, corrects it, and gets drafts in the ticked languages | Sarvam AI account and key, five real menus (24 Dec); Roles and one Save for the last step, adding dishes. It also builds the safe file upload that Photos uses later | 3.5 | In the admin dashboard, upload a real printed menu, compare the draft with the paper, correct it and add it to the test restaurant. On a real iPhone, upload one menu photo from the camera and one from the photo library. You also get a list of the mistakes found on the five menus |
| 24–26 Dec | 1 | **Roles and one Save** | Owners and Managers change anything and press one Save, with no review by Menuly. An Owner or Manager approves the menu the team prepared. After that the team needs proof of the restaurant's request before it can save, and the Owner is told. The Owner switches what each role may do. **Also:** a small test page for the Pay with UPI button | Your approval of this plan | 3 | As the Owner, change a dish and press Save. As Menuly, send a prepared menu and approve it as the Owner; then try a change without proof (refused) and with it, and read the Owner's notice. For UPI: open the test page on each phone, type a UPI ID and ₹1, press Pay with UPI, and note which payment app opens and whether the amount is filled in |
| 27 Dec | 1 | **Four languages** | Everyone uses both dashboards, the login screens and the emails in English, Kannada, Hindi or Tamil | Roles and one Save | 1 | Switch the language on the login screen and on a few pages; ask for a password reset and read the email |
| 28–29 Dec | 1 | **Photos** (uploads only) | The restaurant or the team adds dish photos, by the same rules as the menu | Roles and one Save; AI menu reader (file upload) | 2 | Take a photo of a dish on your phone, upload it as the Owner and see it on the dish. On a real iPhone, upload once from the camera and once from the photo library |
| 27–31 Dec | 2 | **Tables and ordering: tables, live orders and the staff side** | Every order shows live on the dashboard with a sound. The team or the Owner sets up tables, each with its own QR code. Staff open a table, take an order by hand, mark items as takeaway, take a takeaway order at the counter or by phone call, confirm orders and answer a waiter call. The restaurant sets who may cancel an ordered item | Roles and one Save | 4 | Open the live orders page on a laptop. On a phone signed in as Staff, open a table, enter an order with one takeaway item and a counter order with a name, and hear both arrive. Cancel one item with a reason, then try cancelling under "Staff" and "Manager and Owner only". Orders and calls from a diner are test ones until 8 January |
| 30–31 Dec | 1 | **Branding and menu designs** (first design) | The restaurant gets its logo, colours and the first menu design | Photos; your screenshots of the first design (28 Dec) | 1.5 | Set a logo and colours and look at the preview |
| 31 Dec – 2 Jan | 1 | **Publishing** | The menu goes live when an Owner or Manager publishes or approves it; after that every Save is live at once. Menuly can hide an item, pause the menu, or go back to an earlier version on request | Branding and menu designs | 2.5 | Approve the test restaurant's menu as the Owner, change a dish and, as Staff, a price, and see both change within a minute |
| 31 Dec – 1 Jan | 2 | **Kitchen screen** | The kitchen sees each order on a screen in its own language, with the items to pack clearly marked, and marks it ready | Tables and the staff side | 1.5 | Open the kitchen screen on a tablet, enter an order on another phone and watch it arrive. Mark a dish as being made: Staff can no longer cancel it, a Manager can |
| 1–5 Jan | 2 | **Bills and payments**, then **Split bill** | Staff make a numbered bill, with the packing charge on its own line where the restaurant has one. The diner sees it, downloads it or presses Pay with UPI; staff mark it paid. An Owner or Manager can cancel a wrong bill. With the split on, each phone pays for its own dishes | Tables and the staff side; the CA's advice, one UPI ID and two or three phones (30 Dec) | 4 | Make a bill for a table, scan the code staff show to open it on another phone, press Pay with UPI with a small real amount, mark it paid. Turn the split on, enter orders as "Phone 1" and "Phone 2", and compare the two bills |
| 3–4 Jan | 1 | **Public menu and QR** | A customer scans the restaurant's QR and reads the menu in the languages the restaurant picked | Publishing | 2 | Scan the test restaurant's QR with an Android phone and an iPhone; switch the language |
| 5–8 Jan | 1 | **Ordering on the diner's phone** | A diner scans the table's QR, picks dishes, adds a cooking request, marks the order or single items as takeaway, sees the packing charge, sends the order and calls the waiter | Public menu and QR; the staff side; Kitchen screen; Bills and payments | 3.5 | Sit at a test table and do one full meal: order three portions with one as takeaway, call the waiter, ask for the bill, pay |
| 6–8 Jan | 2 | **Phone login**, first part: the code by email and the PIN; the WhatsApp code if Meta is ready | Restaurant users sign in with their phone number and a code, with an optional PIN | Roles and one Save; WhatsApp setup with Meta (started by 26 Dec) | 2.5 | Sign in with a code by email, set a PIN, sign in again; with Meta ready, invite your own second number as Staff |
| 8–10 Jan | 1 and 2 | **Try everything** | One full order works from scan to paid bill at a test restaurant | All of the above | 2.5 | Run a mock service with two phones and a tablet, one takeaway order included; each problem goes on one list |

### After 10 January: ready for a real restaurant

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 11–12 Jan | 1 | **Restaurant's own menu upload** | An Owner or Manager uploads a photo or PDF of their menu, checks and corrects what the AI read, and publishes it without Menuly. They can write their own translations | AI menu reader; Publishing | 2 | As the Owner of a new test restaurant, photograph a menu with your phone, correct the draft, publish it and open the public menu |
| 13–14 Jan | 1 | **Offline ordering** | An order waits on the phone or tablet when the internet drops and sends itself within 5 minutes; later the phone asks first | Ordering on the diner's phone | 2 | Turn on flight mode, send an order, turn it off after one minute, then try again after six |
| 15 Jan | 1 | **Second menu design** | The restaurant chooses between two designs | Your screenshots of the second design (10 Jan) | 1 | Switch the design and look at the menu |
| 16 Jan | 1 | **Owner report** | The Owner gets a daily or weekly report of what others changed | Roles and one Save; Publishing | 1 | Change a dish as the Manager and read the Owner's report the next morning |
| 11–12 Jan | 2 | **Kitchen printing** | Orders print as tickets in the kitchen's language | Kitchen screen; a test printer with Server Direct Print (5 Jan) | 2 | Print one ticket in Kannada and one in Tamil |
| 13 Jan | 2 | **Printed bills** | Staff can print any bill at the counter, from the computer's browser or on a counter printer. A second print says "Duplicate", a cancelled bill "Cancelled" | Kitchen printing; Bills and payments; a computer with an 80 mm printer, and an A4 printer (10 Jan); the CA's advice on the printed format | 1 | Print one bill from the browser on 80 mm paper and on A4, and on the counter printer. Print it again and look for "Duplicate" and the same bill number |
| 14–15 Jan | 2 | **WhatsApp bills** | A diner who agrees gets the bill as a link on WhatsApp | Bills and payments; WhatsApp setup with Meta; for a restaurant that serves alcohol, Meta's rule checked first | 2 | Give your own number at billing and open the link |
| 16–20 Jan | 2 | **Takeaway from home** | A customer orders from the online menu for pickup, with name and phone number, and pays an advance by UPI to the restaurant. Staff check the money and accept in one step, or change the time. The dashboard lists refunds due. The restaurant can switch it off or pause it | Ordering on the diner's phone; Kitchen printing; WhatsApp bills; the UPI button test on real phones; the CA's advice on advances | 5 | On your own phone, order from the test restaurant and send the small real advance to your UPI ID. Accept it on the dashboard, collect it and pay the rest. Then try a changed time, a cancellation with a refund, and "Payment not found" |
| 17–19 Jan | 1 | **Delivery orders** (the upload) | The restaurant uploads its Swiggy, Zomato or Zaaroz report or screenshots, checks the list and saves it; the orders count in the day's sales. Typing one order or a day's total stays possible | Bills and payments; AI menu reader; one real report and one screenshot of each app (16 Jan) | 3 | Upload a real report, correct one row, save it and look at the day's sales. Upload it again: nothing changes |
| 20–21 Jan | 1 | **Monitoring** | The team is warned when something fails, ordering, printing and messages included | The working version | 2 | Watch a test alarm reach your phone |
| 21 Jan | 2 | **Subscription plans** | Menuly offers a QR menu plan and a plan with ordering and switches features per restaurant; a Platform Owner changes prices | Bills and payments; Ordering on the diner's phone; your plans and prices (10 Jan) | 1 | Move the test restaurant to the QR menu plan and see ordering disappear |
| 22–23 Jan | 2 | **Phone login**, the rest | Restaurant users sign in with a code on WhatsApp; the team helps with a forgotten PIN | WhatsApp setup with Meta | 2 | Invite your own second number as Staff and sign in with the WhatsApp code |
| 22 Jan | 1 | **On-site photo shoots** | The team plans a shoot and assigns a photographer | Photos | 1 | Plan a shoot and open it as the photographer |
| 23 Jan | 1 | **Adding a language later** | A language picked later is translated by AI, only for the dishes without it; an edited dish is translated again on its own. Until then a person types these translations | AI menu reader; Publishing | 1 | Add Hindi to the test restaurant and see only the missing dishes translated; change one description and see one new draft |
| 24 Jan | 1 | Fixes from trying the tasks above | — | — | 1 | — |
| 25–27 Jan | 1 | **Testing and rehearsal** | Nothing new: the real server is tested under load, with a restore and failures | Everything above | 3 | Read the results; a failed target comes to you |
| 24–27 Jan | 2 | **Wording fixes** | Kannada, Hindi and Tamil read naturally | Native speakers (20 Jan) | 1 to 3 | The native speakers read the screens |
| 28–30 Jan | 1 and 2 | **Launch checks** and fixes | The first restaurant can open | Testing and rehearsal | 3 | Go through the launch checklist and sign it |
| 31 Jan | 1 and 2 | Spare day | — | — | 1 | — |
| 1 Feb | — | **First restaurant opens** | Real diners order | Launch checks | — | Eat there |

### The way to 1 February

- Takeaway from home takes 5 days, the delivery app upload 3 days and printed bills 1 day. Together with the menu rules and the restaurant's own menu upload, and Adding a language later, the work after 10 January fills the sessions until 24 January. The rehearsal and the launch checks need six days after that.
- Takeaway from home itself can be tried from 20 January.
- 1 February is a Monday, so support is open on the first days. One spare day comes before it. After that the date moves with the first delay.

### What does not fit by 10 January

- **Not in the 10 January version:** the restaurant's own menu upload and translations (the team does both until then), adding a language later with AI, offline ordering, printed kitchen tickets, printed bills, bills on WhatsApp, takeaway from home, delivery app orders, the second menu design, on-site photo shoots, subscription plans, monitoring, the rehearsal and the launch.
- **The Owner report** is on 16 January, because the working version does not need it.
- **Phone login** is split. The code by email and the PIN come by 8 January, the WhatsApp code by then only if Meta is ready, otherwise by 23 January.
- **The phone number box** on the bill appears together with WhatsApp bills, since the number has no other use.
- **There is no spare day inside 24 December to 8 January.** The only buffer is the two and a half days of trying everything. The likeliest to run late are Roles and one Save, AI menu reader, Publishing, and Bills and payments. The split bill moves first, then phone login.
- **The first ten days are for trying, not for real diners:** the restore test, the load test and the native speakers' check come later. If the CA's advice is not there by 30 December, the bill is built for trying only and is corrected before the first restaurant.

### Limits to expect

- The AI menu reader makes mistakes, most likely with prices, Kannada names and the English draft. A person must compare every dish with the paper.
- Where the kitchen has only printed tickets, "cooking has started" means that the printer took the ticket.
- The browser does not tell Menuly whether paper came out. After a paper jam or a closed print window, the next print of that bill says "Duplicate".
- Printing from the browser uses the computer's own print window and paper size. Staff choose the printer there once.
- A waiting order sends itself only while the menu page is open. If the diner closes the page, it asks when they open it again.
- The Pay with UPI button may be blocked on some phones. The counter stays the fallback. Menuly cannot see whether a payment arrived, so staff check it and mark the bill paid.
- For an advance too, only the restaurant can see whether the money arrived. A false reference number is caught only when staff check their UPI app.
- Where the kitchen has only printed tickets, a customer who orders for "as soon as possible" can no longer get a refund moments after staff accept. The page says so before payment.
- The live orders page must stay open, with the sound switched on by one tap.
- A delivery report or screenshot can show a customer's name or number. Menuly does not save them, but a PDF or screenshot passes through Sarvam AI. An Excel or CSV report does not, so it is the better choice.
- Delivery apps change their report formats without notice. Then the upload needs a fix, and typing in the day's total is the backup.
- Backups are kept for 14 days, so a deleted phone number leaves the last backup up to 14 days later.

## Production

- Release `45d576d` (menu translations included), deployed on 2026-12-22.
- The server is stopped until it is needed. The founder starts it before each deploy or test. It runs all the time once restaurants are onboarded.
- No restaurant uses it yet, and no Savings Plan is bought.
- Two Platform Owners are enrolled.

## Founder still has to do

| By | What | What waits for it |
|---|---|---|
| 24 Dec | Merge the pull request of this plan | Every phase 2 task |
| 24 Dec | The Sarvam AI account and key are ready. Put the key in the server's parameter store, and save it as a network secret for `api.sarvam.ai` in the cloud environment `menuly`, so the sessions can test with it. Check in Sarvam's terms whether uploaded files are stored or used for training, also for delivery app files that show customer details. Never paste the key into chat or the repository | AI menu reader |
| 24 Dec | The five printed menus are ready, two of them in Kannada. Upload them to the session of AI menu reader; they stay out of the repository | AI menu reader |
| 26 Dec | Start the WhatsApp setup with Meta: business account, phone number, payment in rupees, business verification. Ask whether a business without a registered company is accepted, and whether one number may send bills for many restaurants | Phone login, WhatsApp bills |
| 27 Dec | Apply the file storage rule that lets the dashboards upload (a small server change this task prepares), before AI menu reader is deployed | AI menu reader, Photos |
| 28 Dec | Screenshots of the first menu design (the second by 10 Jan) | Branding and menu designs, Second menu design |
| 30 Dec | A CA's advice on the three bill types, the bill format on screen and printed (80 mm and A4, with "Duplicate" and "Cancelled"; the printed part by 10 Jan at the latest), numbering, corrections and the tax rate; also the tax on the packing charge and on takeaway, and how to bill an advance, a kept advance and a refund (these by 14 Jan at the latest); also that delivery app orders need no GST bill | Bills and payments; Printed bills; Takeaway from home |
| 30 Dec | One restaurant's UPI ID and two or three phones, an iPhone included | The UPI button test; Takeaway from home |
| 5 Jan | A test printer; the seller confirms "Server Direct Print", and whether it also works as a normal printer installed on a computer | Kitchen printing, Printed bills |
| 10 Jan | A computer with an 80 mm printer installed, and any A4 printer. If the test printer cannot be installed on a computer, a second 80 mm printer | Printed bills |
| 10 Jan | Subscription plans: what each includes, and prices | Subscription plans |
| 16 Jan | One real report file and one screenshot each from Swiggy, Zomato and Zaaroz, with customer details removed. Never put them in the repository | Delivery orders |
| 20 Jan | Native speakers for Kannada, Hindi and Tamil | Wording fixes |
| Before the first restaurant | Short advice on keeping phone numbers, the required one of takeaway from home included | Launch checks |
| Every day | Merge both sessions' work and read two short reports | The next day's tasks |

## Open questions

- **The kitchen's language (Kitchen screen):** a kitchen may work in a language the menu does not show (D-128), and the menu is then not translated into it (D-120). To be asked before Kitchen screen is planned.
- **Speed target for a photo batch (Photos):** D-83's 60-photo test names HEIC files, which are not accepted (D-161). Recommendation: the same number and sizes as JPEG.

New questions found while building are added here and brought to the founder.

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
| — | Adding a language later | `adding-a-language-later.md` |
| — | Takeaway from home | `takeaway-from-home.md` |
| — | Offline ordering | `offline-ordering.md` |
| — | Second menu design | `second-menu-design.md` |
| — | Owner report | `owner-report.md` |
| — | Kitchen printing | `kitchen-printing.md` |
| — | Printed bills | `printed-bills.md` |
| — | WhatsApp bills | `whatsapp-bills.md` |
| — | On-site photo shoots | `on-site-photo-shoots.md` |
| — | Subscription plans | `subscription-plans.md` |
| — | Wording fixes | `wording-fixes.md` |

Phases of a task: Plan, Build, Review and close.
