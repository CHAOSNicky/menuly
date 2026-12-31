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
- Roles and one Save, merged on 2026-12-23 (pull request 34)
- AI menu reader, merged on 2026-12-24 (pull request 35)
- Four languages, merged on 2026-12-25 (pull request 41)
- Photos, merged on 2026-12-28 (pull request 42)
- Tables and ordering, merged on 2026-12-28 (pull request 44); closing a table is not yet tried on real phones
- Branding and menu designs, merged (pull request 46): both menu designs, more dish details and Menuly's brand on the dashboards
- Kitchen screen, merged on 2026-12-29 (pull request 47); not yet tried on a tablet and a phone
- Publishing, merged on 2026-12-30 (pull request 48); the founder's own try is left

## Current task

**Public menu and QR** (Session 1): the build is done, the reviews are answered and their fixes are in; the claude-security scan is left. Plan: [`plans/public-menu-and-qr.md`](plans/public-menu-and-qr.md).

**Next:** Bills and payments (Session 2); Restaurant's own menu upload (Session 1) after Public menu and QR. Each task needs the founder's go-ahead.

## Phase 2 task list

A working version to try by **about 23 January 2027**. The first restaurant opens on **Monday 22 February 2027**, with six spare days before it. Everything below is built before that day (D-180). Dates and sizes are estimates and count on a start on 24 December. A size is in working days of one session, with its review. Two sessions run every day: **Session 1** builds the menu side and later the customer side, **Session 2** the ordering side.

**How to try anything:** merge the task, start the server, approve *Deploy*, then open the address below on your phone or laptop. "Test restaurant" means a restaurant of the kind `test` that you create in the admin dashboard.

### By about 23 January: a working version to try

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 24–27 Dec | 2 | **AI menu reader** (the team's menu upload) | The Menuly team uploads a photo or PDF of a printed menu, ticks the languages this menu needs, checks the draft with the doubtful fields highlighted, corrects it, and gets drafts in the ticked languages | Sarvam AI account and key, five real menus (24 Dec); Roles and one Save for the last step, adding dishes. It also builds the safe file upload that Photos uses later | 3.5 | In the admin dashboard, upload a real printed menu, compare the draft with the paper, correct it and add it to the test restaurant. On a real iPhone, upload one menu photo from the camera and one from the photo library. You also get a list of the mistakes found on the five menus |
| 24–26 Dec | 1 | **Roles and one Save** | Owners and Managers change anything and press one Save, with no review by Menuly. An Owner or Manager approves the menu the team prepared. After that the team needs proof of the restaurant's request before it can save, and the Owner is told. The Owner switches what each role may do. **Also:** a small test page for the Pay with UPI button | Your approval of this plan | 3 | As the Owner, change a dish and press Save. As Menuly, send a prepared menu and approve it as the Owner; then try a change without proof (refused) and with it, and read the Owner's notice. For UPI: open the test page on each phone, type a UPI ID and ₹1, press Pay with UPI, and note which payment app opens and whether the amount is filled in |
| 27 Dec | 1 | **Four languages** | Everyone uses both dashboards, the login screens and the emails in English, Kannada, Hindi or Tamil | Roles and one Save | 1 | Switch the language on the login screen and on a few pages; ask for a password reset and read the email |
| 28–29 Dec | 1 | **Photos** (uploads only) | The restaurant or the team adds dish photos, on the dish or many at once on a Photos page, by the same rules as the menu. The photos come from the restaurant, or are AI images made by the team (D-182) | Roles and one Save; AI menu reader (file upload) | 2 | Take a photo of a dish on your phone, upload it as the Owner and see it on the dish. On a real iPhone, upload once from the camera and once from the photo library |
| 30 Dec – 4 Jan | 1 | **Branding and menu designs** (both designs) | The restaurant gets its logo, cover, colours and one of two menu designs, with search and "Veg only", and more details on each dish. Both dashboards get Menuly's brand | Photos; the two designs and the brand pack | 5.5 | Set a logo and colours and look at the preview |
| 4–6 Jan | 1 | **Publishing** | The menu goes live when an Owner or Manager publishes or approves it; after that every Save is live at once. Menuly can hide an item, pause the menu, or go back to an earlier version on request | Branding and menu designs | 2.5 | Approve the test restaurant's menu as the Owner, change a dish and, as Staff, a price, and see both change within a minute |
| 27 Dec – 2 Jan | 2 | **Tables and ordering: tables, live orders and the staff side** | Every order shows live on the dashboard with a sound. The team or the Owner sets up tables, each with its own QR code. **A phone's first order waits until the waiter enters its PIN at the table**; the first phone becomes the main phone and allows the others. Staff choose, change or remove phones, take an order by hand, mark items as takeaway, take a takeaway order at the counter or by phone call, confirm orders and answer a waiter call. The restaurant sets who may cancel an ordered item, and who has Counter access | **The merge of this plan's pull request**; Roles and one Save | 6.5 | Open the live orders page on a laptop, and a small test page on two phones that stands in for the diner's menu. Send an order from the first phone, read its PIN and enter it as Staff; send one from the second phone and tap Yes, then try No and no answer. Let one order wait 5 and 15 minutes. Enter an order by hand with one takeaway item. Cancel one item with a reason, with and without Counter access |
| 3–4 Jan | 2 | **Kitchen screen** | The kitchen sees each order on a screen in its own language, with the items to pack clearly marked, and marks it ready | Tables and the staff side | 1.5 | Open the kitchen screen on a tablet, enter an order on another phone and watch it arrive. Mark a dish as being made: Staff can no longer cancel it, a Manager or Counter access can |
| 7–8 Jan | 1 | **Public menu and QR** | A customer scans the restaurant's QR and reads the menu in the languages the restaurant picked | Publishing | 2 | Scan the test restaurant's QR with an Android phone and an iPhone; switch the language |
| After Public menu and QR | 1 | **Menu not found for unknown addresses** (D-201) | A mistyped restaurant address shows the "menu not found" page, not a browser error | Public menu and QR; you apply a small server change | 1 | Open an address that no restaurant has |
| 4–9 Jan | 2 | **Bills and payments** | The customer makes the numbered bill on the main phone, or staff make it, with the packing charge and the rounding on their own lines. The customer sees it, downloads it or presses Pay with UPI. Staff tap Mark as paid and confirm on a second screen, also for part cash and part UPI. A wrong bill can be cancelled with a reason. When it is paid, all phones are disconnected | Tables and the staff side; the CA's advice, one UPI ID and two or three phones (3 Jan) | 5 | Make a bill on the main phone, press Pay with UPI with a small real amount, and mark it paid in two steps. Pay another one half in cash, half by UPI. Then send a new order from the same phone: it needs a new PIN |
| 9–10 Jan | 1 | **Restaurant's own menu upload** | An Owner or Manager uploads a photo or PDF of their menu, checks and corrects what the AI read, and publishes it without Menuly. They can write their own translations | AI menu reader; Publishing | 2 | As the Owner of a new test restaurant, photograph a menu with your phone, correct the draft, publish it and open the public menu |
| 11–13 Jan | 1 | **Owner report** | The Owner gets a daily or weekly report of what others changed. It is built so that edits of orders, bills, refunds and coupons, with name, time and reason, show up as each of those tasks is finished. **Also, for the Menuly team:** one list, across all restaurants, of dishes whose diet details wait for confirmation, and the log of all changes made on request | Roles and one Save; Publishing | 2.5 | Change a dish as the Manager and read the Owner's report the next morning; look again after Bill corrections and refunds. In the admin dashboard, open both lists with two test restaurants and find a waiting dish and a change on request of each |
| 13–14 Jan | 1 | **Adding a language later** | A language picked later is translated by AI, only for the dishes without it; an edited dish is translated again on its own. Until then a person types these translations | AI menu reader, whose pull request brings its decision; Publishing | 1 | Add Hindi to the test restaurant and see only the missing dishes translated; change one description and see one new draft |
| 9–10 Jan | 2 | **Split bill** | With the split on, each phone makes the bill for its own part and pays for its own dishes | Bills and payments | 1.5 | Turn the split on, order from two phones, make both bills and compare them with the total |
| 14–19 Jan | 1 | **Ordering on the diner's phone** | A diner scans the table's QR, picks dishes, adds a cooking request, marks the order or single items as takeaway, sees the packing charge where the restaurant adds it automatically and sends the order. The phone shows the PIN, "Allow this phone?", "Call the staff", handing over the main phone, Call waiter and Generate bill | Public menu and QR; the staff side; Kitchen screen; Bills and payments; Split bill | 5.5, plus the second design's screens | Sit at a test table with two phones and do one full meal: PIN, second phone, three portions with one as takeaway, call the waiter, make the bill, pay |
| 11–13 Jan | 2 | **Phone login**, first part: the code by email and the PIN; the WhatsApp code if Meta is ready | Restaurant users sign in with their phone number and a code, with an optional PIN | Roles and one Save; WhatsApp setup with Meta (started by 26 Dec) | 2.5 | Sign in with a code by email, set a PIN, sign in again; with Meta ready, invite your own second number as Staff |
| 13–16 Jan | 2 | **Bill corrections and refunds** | Owner, Manager and Counter access undo a payment, also when the next customers sit at the table, correct a bill that is made, refund a table bill and give a discount, each with a reason and a second confirmation | Bills and payments; Split bill; the CA's advice on them (12 Jan) | 3 | Mark a bill paid, seat new customers at the table, undo the payment: the old bill is unpaid with its number, the new table is unchanged. Correct a bill and look at both numbers. Try each as Staff without Counter access: refused |
| 17–18 Jan | 2 | **Moving and joining tables** | Staff move customers to another table with their orders and phones, or join two tables into one bill | Bills and payments; Split bill; Ordering on the diner's phone | 1.5 | Move a table in the middle of a meal and order again; join two tables and make one bill |
| 20–21 Jan | 1 | **Offline ordering** | An order waits on the phone or tablet when the internet drops and sends itself within 5 minutes; later the phone asks first | Ordering on the diner's phone | 2 | Turn on flight mode, send an order, turn it off after one minute, then try again after six |
| 22–23 Jan | 1 and 2 | **Try everything** | One full order works from scan to paid bill at a test restaurant | All of the above | 2 | Run a mock service with two phones and a tablet, the PIN, a corrected bill and one takeaway order included; each problem goes on one list |

### After that: ready for a real restaurant

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 24–27 Jan | 2 | **Paid add-ons** | A dish offers priced extras; the diner picks them, the kitchen sees them and the bill charges them | Ordering on the diner's phone; Bills and payments; its plan | 3.5 | Order a dish with an extra and check the kitchen screen and the bill |
| 27–29 Jan | 2 | **Kitchen printing** | Orders print as tickets in the kitchen's language | Kitchen screen; a test printer with Server Direct Print (18 Jan) | 2 | Print one ticket in Kannada and one in Tamil |
| 24–26 Jan | 1 | **Delivery orders** (the upload) | The restaurant uploads its Swiggy, Zomato or Zaaroz report or screenshots, checks the list and saves it; the orders count in the day's sales. Typing one order or a day's total stays possible | Bills and payments; AI menu reader; one real report and one screenshot of each app (21 Jan) | 3 | Upload a real report, correct one row, save it and look at the day's sales. Upload it again: nothing changes |
| 29 Jan | 2 | **Printed bills** | Staff can print any bill at the counter, from the computer's browser or on a counter printer. A second print says "Duplicate", a cancelled bill "Cancelled" | Kitchen printing; Bills and payments; Split bill; a computer with an 80 mm printer, and an A4 printer (22 Jan); the CA's advice on the printed format | 1 | Print one bill from the browser on 80 mm paper and on A4, and on the counter printer. Print it again and look for "Duplicate" and the same bill number |
| 30 Jan – 2 Feb | 2 | **WhatsApp bills** | A diner who gives a number gets the bill as a link on WhatsApp. At the counter staff type in the number, or print the bill | Bills and payments; WhatsApp setup with Meta; for a restaurant that serves alcohol, Meta's rule checked first | 2.5 | Give your own number at billing and open the link; do the same for a counter order |
| 27 Jan | 1 | **Cash count** | At closing, staff with the right count the cash; the page shows what the bills say and the difference | Bill corrections and refunds | 1 | Pay two bills in cash, count, and type an amount that is ₹10 short |
| 28 Jan | 1 | Fixes from trying the tasks above | — | — | 1 | — |
| 2–6 Feb | 2 | **Takeaway from home** | A customer orders from the online menu for pickup, with name and phone number, and pays an advance by UPI to the restaurant. Staff check the money and accept in one step, or change the time. The dashboard lists refunds due; Counter access marks them done. The restaurant can switch it off or pause it | Ordering on the diner's phone; Kitchen printing; WhatsApp bills; the UPI button test on real phones; the CA's advice on advances | 5 | On your own phone, order from the test restaurant and send the small real advance to your UPI ID. Accept it on the dashboard, collect it and pay the rest. Then try a changed time, a cancellation with a refund, and "Payment not found" |
| 29 Jan – 2 Feb | 1 | **Coupons and saved spend** | At a table the customer can give a WhatsApp number to earn coupons, or skip. Paid bills add up; at the target a one-time code comes on WhatsApp and is used on a later bill. The restaurant sets the rules | WhatsApp bills; Bill corrections and refunds; Ordering on the diner's phone; the legal advice and Meta's answer on offers, the approved coupon message, the CA's advice on coupons (all 24 Jan) | 5 | Set a low target, pay two bills with your own number and get the code. Use it on the next bill. Undo a payment and see the spend go back |
| 7 Feb | 2 | **Subscription plans** | Menuly offers a QR menu plan and a plan with ordering and switches features per restaurant; a Platform Owner changes prices | Bills and payments; Ordering on the diner's phone; your plans and prices (10 Jan) | 1 | Move the test restaurant to the QR menu plan and see ordering disappear |
| 7–9 Feb | 2 | **Phone login**, the rest | Restaurant users sign in with a code on WhatsApp; the team helps with a forgotten PIN. The Owner gets the reminders about the trial and the subscription on WhatsApp too | WhatsApp setup with Meta | 2 | Invite your own second number as Staff and sign in with the WhatsApp code |
| 3–4 Feb | 1 | **Monitoring** | The team is warned when something fails, ordering, printing and messages included | The working version | 2 | Watch a test alarm reach your phone |
| 5–7 Feb | 1 | **WhatsApp offers** | The restaurant sends joined customers an offer, a new dish or an event. It sees how many messages are left this month. Every message has a link to stop | Coupons and saved spend; Subscription plans, with the number of offer messages of each plan; the approved offer messages (24 Jan) | 2.5 | Send an offer to your own number, press the stop link, send another one: nothing comes |
| 9–11 Feb | 2 | Fixes from trying the tasks above | — | — | 3 | — |
| 8 Feb | 1 | **Diner ratings** | After paying, a diner rates the dishes; a dish shows its stars and how many rated it | Bills and payments; Ordering on the diner's phone; its plan | 1 | Pay a test bill, rate a dish and look at the menu |
| 10–12 Feb | 1 | **Testing and rehearsal** | Nothing new: the real server is tested under load, with a restore and failures | Everything above | 3 | Read the results; a failed target comes to you |
| 10–12 Feb | 2 | **Wording fixes** | Kannada, Hindi and Tamil read naturally | Native speakers (4 Feb) | 1 to 3 | The native speakers read the screens |
| 13–15 Feb | 1 and 2 | **Launch checks** and fixes | The first restaurant can open | Testing and rehearsal | 3 | Go through the launch checklist and sign it |
| 16–21 Feb | 1 and 2 | Spare days | — | — | 6 | — |
| 22 Feb | — | **First restaurant opens** | Real diners order | Launch checks | — | Eat there |

### The way to 22 February

- The table PIN and the main phone, the customer's own bill, corrections and refunds, moving tables, the cash count, coupons and offers add about 21 days of work, which is about 11 days with two sessions. Both menu designs at once, the new dashboard look, paid add-ons and diner ratings come on top.
- Without any delay everything is ready on 15 February. The six spare days cover the late answers of Meta, the CA and the legal advice, and tasks that take longer.
- 22 February is a Monday, so support is open on the first days.

### What is not in the first working version

- **Photos taken by Menuly:** photo shoots and the photography package come in the next phase (D-182).
- Paid add-ons, diner ratings, printed kitchen tickets, printed bills, bills on WhatsApp, the cash count, takeaway from home, delivery app orders, coupons and offers, subscription plans, monitoring, the rehearsal and the launch.
- **Phone login** is split. The code by email and the PIN come by 13 January, the WhatsApp code by then only if Meta is ready, otherwise by 3 February.
- **The box for a phone number** comes with WhatsApp bills, and the question when the menu opens with Coupons and saved spend.
- **There is no spare day before the two days of trying everything.** The likeliest to run late are Branding and menu designs, Bills and payments, and Ordering on the diner's phone.
- **The working version is for trying, not for real diners:** the restore test, the load test and the native speakers' check come later. If the CA's advice is not there in time, bills are built for trying only and corrected before the first restaurant.

### Limits to expect

- The AI menu reader makes mistakes, most likely in the English draft and in single letters of Kannada names. Photos of paper menus are not tested yet. A person must compare every dish with the paper.
- Where the kitchen has only printed tickets, "cooking has started" means that the printer took the ticket.
- The browser does not tell Menuly whether paper came out. After a paper jam or a closed print window, the next print of that bill says "Duplicate".
- Printing from the browser uses the computer's own print window and paper size. Staff choose the printer there once.
- A waiting order sends itself only while the menu page is open. If the diner closes the page, it asks when they open it again.
- The Pay with UPI button may be blocked on some phones. The counter stays the fallback. Menuly cannot see whether a payment arrived, so staff check it and mark the bill paid.
- For an advance too, only the restaurant can see whether the money arrived. A false reference number is caught only when staff check their UPI app.
- Where the kitchen has only printed tickets, a customer who orders for "as soon as possible" can no longer get a refund moments after staff accept. The page says so before payment.
- The live orders page must stay open, with the sound switched on by one tap.
- The first order of a table waits for the waiter. In a full house this takes time; staff can also enter the order by hand.
- The PIN proves that someone was at the table, not who. A guest who leaves can still order from outside until the bill is paid or staff remove the phone.
- Mark as paid trusts the staff member who taps it. The two steps prevent mistakes, the Owner's report and the cash count show misuse.
- Meta decides whether an offer message is approved and may deliver fewer offers to a person who gets many. A restaurant that serves alcohol may not be allowed to send some of them.
- One Menuly number writes for all restaurants. If many people block it, bills and login codes suffer too, which is a reason for the monthly number of offers.
- A delivery report or screenshot can show a customer's name or number. Menuly does not save them, but a PDF or screenshot passes through Sarvam AI. An Excel or CSV report does not, so it is the better choice.
- Delivery apps change their report formats without notice. Then the upload needs a fix, and typing in the day's total is the backup.
- Backups are kept for 14 days, so a deleted phone number leaves the last backup up to 14 days later.

## Production

- Release `391ad3c` (Four languages included), deployed on 2026-12-25. AI menu reader was deployed before it, on 2026-12-24.
- The server is stopped until it is needed. The founder starts it before each deploy or test. It runs all the time once restaurants are onboarded.
- No restaurant uses it yet, and no Savings Plan is bought.
- Two Platform Owners are enrolled.

## Founder still has to do

| By | What | What waits for it |
|---|---|---|
| 24 Dec | The Sarvam AI account and key are ready. Put the key in the server's parameter store, and save it as a network secret for `api.sarvam.ai` in the cloud environment `menuly`, so the sessions can test with it. Check in Sarvam's terms whether uploaded files are stored or used for training, also for delivery app files that show customer details. Never paste the key into chat or the repository | AI menu reader |
| 26 Dec | Start the WhatsApp setup with Meta: business account, phone number, payment in rupees, business verification. Ask whether a business without a registered company is accepted, whether one number may send bills **and offers** for many restaurants, whether a number given beside a clear line, without a tick box, is enough agreement for offers, and what an offer message costs | Phone login, WhatsApp bills, Coupons and saved spend, WhatsApp offers |
| 27 Dec | Apply the file storage rule that lets the dashboards upload (a small server change this task prepares), before AI menu reader is deployed | AI menu reader, Photos |
| After the deploy of AI menu reader | Try two photos of paper menus, one in Kannada | AI menu reader |
| 3 Jan | A CA's advice on the three bill types, the bill format on screen and printed (80 mm and A4, with "Duplicate" and "Cancelled"; the printed part by 22 Jan at the latest), numbering, rounding off and the tax rate, and whether the customer may make the bill on their phone; also the tax on the packing charge and on takeaway, and that delivery app orders need no GST bill | Bills and payments; Printed bills |
| 3 Jan | One restaurant's UPI ID and two or three phones, an iPhone included | The UPI button test; Takeaway from home |
| 10 Jan | Subscription plans: what each includes, prices, and **how many offer messages a month** | Subscription plans, WhatsApp offers |
| 12 Jan | The CA's advice on corrected bills, undoing a payment, refunds of a paid bill, and the tax on a discount | Bill corrections and refunds |
| 18 Jan | A test printer; the seller confirms "Server Direct Print", and whether it also works as a normal printer installed on a computer | Kitchen printing, Printed bills |
| 21 Jan | One real report file and one screenshot each from Swiggy, Zomato and Zaaroz, with customer details removed. Never put them in the repository | Delivery orders |
| 22 Jan | A computer with an 80 mm printer installed, and any A4 printer. If the test printer cannot be installed on a computer, a second 80 mm printer | Printed bills |
| 24 Jan | Short legal advice on customers' numbers: whether giving the number may count as agreeing to the bill, coupons and offers together without a tick box; keeping the number and the spend for 12 months; customers under 18; the required number of takeaway from home | Coupons and saved spend, WhatsApp offers, Launch checks |
| 24 Jan | The CA's advice on the tax on coupons, and on how to bill an advance, a kept advance and a refund of it | Coupons and saved spend; Takeaway from home |
| 24 Jan | Meta's approval of the coupon and offer messages in four languages. Claude writes them by 10 Jan, you submit them | Coupons and saved spend, WhatsApp offers |
| 24 Jan | Meta's approval of the reminder messages about the trial and the subscription, in four languages. Claude writes them by 10 Jan, you submit them | The WhatsApp reminders, built with the rest of Phone login |
| 4 Feb | Native speakers for Kannada, Hindi and Tamil | Wording fixes |
| Every day | Merge both sessions' work and read two short reports | The next day's tasks |

## Open questions

- Whether the public menu may weigh more in Kannada, Hindi and Tamil (D-92, D-65; doc 08 QR-4). The limits are 300 KB for 150 dishes and 360 KB for 300. English passes everywhere. Measured with 150 dishes: Kannada up to 322 KB, Hindi up to 365 KB, Tamil up to 302 KB; with 300 dishes only Hindi is over, up to 390 KB. The cause is the fonts of these scripts. **Recommendation:** make the fonts smaller in a small task before Launch checks, and keep the limits.
- Whether `.claude/rules/frontend.md` gets this rule (doc 13 §8), because a style of the menu designs twice reached an element it was not written for: "After a change in `packages/menu-render`, run `menu-designs.spec.ts`; search for a new class name before using it."
- When the Overview page (sales, orders, top dishes) and the Analytics numbers of the dashboard design are built. The Overview page needs bills. Analytics of viewed dishes stays excluded in the first pilot (D-23).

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
| — | Bill corrections and refunds | `bill-corrections-and-refunds.md` |
| — | Moving and joining tables | `moving-and-joining-tables.md` |
| — | Cash count | `cash-count.md` |
| — | Coupons and saved spend | `coupons-and-saved-spend.md` |
| — | WhatsApp offers | `whatsapp-offers.md` |
| — | Adding a language later | `adding-a-language-later.md` |
| — | Delivery orders | `delivery-orders.md` |
| — | Ordering on the diner's phone | `ordering-on-the-diners-phone.md` |
| — | Phone login | `phone-login.md` |
| — | Restaurant's own menu upload | `restaurant-menu-upload.md` |
| — | Menu not found for unknown addresses | `menu-not-found-address.md` |
| — | Takeaway from home | `takeaway-from-home.md` |
| — | Offline ordering | `offline-ordering.md` |
| — | Paid add-ons | `paid-add-ons.md` |
| — | Diner ratings | `diner-ratings.md` |
| — | Owner report | `owner-report.md` |
| — | Kitchen printing | `kitchen-printing.md` |
| — | Printed bills | `printed-bills.md` |
| — | WhatsApp bills | `whatsapp-bills.md` |
| — | Subscription plans | `subscription-plans.md` |
| — | Wording fixes | `wording-fixes.md` |

Phases of a task: Plan, Build, Review and close.
