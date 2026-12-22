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

**Phase 2 plan:** written; it waits for the founder's approval and the answers to the open questions. Nothing of phase 2 is built.

**Next, after approval:** Roles and one Save (Session 1) and AI menu reader (Session 2), side by side. Each task needs the founder's go-ahead.

## Phase 2 task list

A working version to try by 10 January 2027, then the first restaurant around 24 January 2027. Dates and sizes are estimates. A size is in working days of one session, with its review. Two sessions run every day: **Session 1** builds the menu side, **Session 2** the ordering side.

**How to try anything:** merge the task, start the server, approve *Deploy*, then open the address below on your phone or laptop. "Test restaurant" means a restaurant of the kind `test` that you create in the admin dashboard.

### By 10 January: a working version to try

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 25–26 Dec | 1 | **Roles and one Save** | Owners and Managers change anything and press one Save; Menuly accepts, or sends it back with a comment. The Owner switches what each role may do. **Also:** a small test page for the Pay with UPI button | Your approval of this plan | 2 | As the Owner, change a dish and press Save. As Menuly, send it back with a comment, then accept the next try. For UPI: open the test page on each phone, type a UPI ID and ₹1, press Pay with UPI, and note which payment app opens and whether the amount is filled in |
| 25–26 Dec | 2 | **AI menu reader** | The Menuly team uploads a photo or PDF of a printed menu and gets a draft menu to check and correct | AI provider account, key and monthly limit (24 Dec); Roles and one Save for the last step, adding dishes. It also builds the safe file upload that Photos uses later | 2 | In the admin dashboard, upload a real printed menu, compare the draft with the paper, correct it and add it to the test restaurant |
| 27 Dec | 1 | **Four languages** | Everyone uses both dashboards, the login screens and the emails in English, Kannada, Hindi or Tamil | Roles and one Save | 1 | Switch the language on the login screen and on a few pages; ask for a password reset and read the email |
| 28–29 Dec | 1 | **Photos** (uploads only) | The restaurant or the team adds dish photos; Menuly reviews them | Roles and one Save; AI menu reader (file upload) | 2 | Take a photo of a dish on your phone, upload it, then accept it as Menuly |
| 27–29 Dec | 2 | **Tables and ordering: tables and the staff side** | The team or the Owner sets up tables, each with its own QR code. Staff open a table, take an order by hand, confirm or cancel items and answer a waiter call | Roles and one Save | 3 | Create three tables, open one, enter an order on a phone signed in as Staff, cancel one item with a reason. Orders and calls from a diner are test ones until 5 January |
| 30–31 Dec | 1 | **Branding and menu designs** (first design) | The restaurant gets its logo, colours and the first menu design | Photos; your screenshots of the first design (28 Dec) | 1.5 | Set a logo and colours and look at the preview |
| 31 Dec – 2 Jan | 1 | **Publishing** | Menuly puts the accepted menu live, goes back to an earlier version, or pauses it. Prices and sold-out marks go live at once | Branding and menu designs | 2.5 | Publish the test restaurant, change a price as Staff and see it change within a minute |
| 30–31 Dec | 2 | **Kitchen screen** | The kitchen sees each order on a screen in its own language and marks it ready | Tables and the staff side | 1.5 | Open the kitchen screen on a tablet, enter an order on another phone and watch it arrive |
| 31 Dec – 3 Jan | 2 | **Bills and payments**, then **Split bill** | Staff make a numbered bill. The diner sees it, downloads it or presses Pay with UPI; staff mark it paid. With the split on, each phone pays for its own dishes | Tables and the staff side; the CA's advice, one UPI ID and two or three phones (30 Dec) | 3.5 | Make a bill for a table, scan the code staff show to open it on another phone, press Pay with UPI with a small real amount, mark it paid. Turn the split on, enter orders as "Phone 1" and "Phone 2", and compare the two bills |
| 3–4 Jan | 1 | **Public menu and QR** | A customer scans the restaurant's QR and reads the menu in four languages | Publishing | 2 | Scan the test restaurant's QR with an Android phone and an iPhone; switch the language |
| 4 Jan | 2 | **Delivery orders** | Staff enter Swiggy and Zomato orders by hand; they count in the day's sales | Bills and payments | 1 | Enter one Swiggy order and check the day's total |
| 5–7 Jan | 1 | **Ordering on the diner's phone** | A diner scans the table's QR, picks dishes, adds a cooking request, sends the order and calls the waiter | Public menu and QR; the staff side; Kitchen screen; Bills and payments | 3 | Sit at a test table and do one full meal: order, call the waiter, ask for the bill, pay |
| 5–7 Jan | 2 | **Phone login** if Meta is ready, otherwise its email-code part and fixes | Restaurant users sign in with their phone number and a code, with an optional PIN | Roles and one Save; WhatsApp setup with Meta (started by 26 Dec) | 3 | Invite your own second number as Staff, sign in, set a PIN, sign in again |
| 8–10 Jan | 1 and 2 | **Try everything** | One full order works from scan to paid bill at a test restaurant | All of the above | 3 | Run a mock service with two phones and a tablet; each problem goes on one list |

### After 10 January: ready for a real restaurant

| Dates | Session | Task | What a user can do | Needs first | Days | How you try it |
|---|---|---|---|---|---|---|
| 11–12 Jan | 1 | **Offline ordering** | An order waits on the phone or tablet when the internet drops and sends itself within 5 minutes; later the phone asks first | Ordering on the diner's phone | 2 | Turn on flight mode, send an order, turn it off after one minute, then try again after six |
| 13 Jan | 1 | **Second menu design** | The restaurant chooses between two designs | Your screenshots of the second design (10 Jan) | 1 | Switch the design and look at the menu |
| 14 Jan | 1 | **Owner report** | The Owner gets a daily or weekly report of what others changed | Roles and one Save; Publishing | 1 | Change a dish as the Manager and read the Owner's report the next morning |
| 11–12 Jan | 2 | **Kitchen printing** | Orders print as tickets in the kitchen's language | Kitchen screen; a test printer with Server Direct Print (5 Jan) | 2 | Print one ticket in Kannada and one in Tamil |
| 13–14 Jan | 2 | **WhatsApp bills** | A diner who agrees gets the bill as a link on WhatsApp | Bills and payments; WhatsApp setup with Meta; for a restaurant that serves alcohol, Meta's rule checked first | 2 | Give your own number at billing and open the link |
| 15–16 Jan | 1 | **Monitoring** | The team is warned when something fails, ordering, printing and messages included | The working version | 2 | Watch a test alarm reach your phone |
| 17 Jan | 1 | **On-site photo shoots** | The team plans a shoot and assigns a photographer | Photos | 1 | Plan a shoot and open it as the photographer |
| 15–17 Jan | 2 | **Subscription plans**, and Phone login if it is not done | Menuly offers a QR menu plan and a plan with ordering, changes prices and switches features per restaurant | Bills and payments; Ordering on the diner's phone; your plans, prices and who may change them (10 Jan) | 1, plus 2 to 3 for Phone login | Move the test restaurant to the QR menu plan and see ordering disappear |
| 18–20 Jan | 1 | **Testing and rehearsal** | Nothing new: the real server is tested under load, with a restore and failures | Everything above | 3 | Read the results; a failed target comes to you |
| 18–20 Jan | 2 | **Wording fixes** | Kannada, Hindi and Tamil read naturally | Native speakers (15 Jan) | 1 to 3 | The native speakers read the screens |
| 21–23 Jan | 1 and 2 | **Launch checks** and fixes | The first restaurant can open | Testing and rehearsal | 3 | Go through the launch checklist and sign it |
| Around 24 Jan | — | **First restaurant opens** | Real diners order | Launch checks | — | Eat there |

### What does not fit by 10 January

- **Not in the 10 January version:** offline ordering, printed kitchen tickets, bills on WhatsApp, the second menu design, on-site photo shoots, subscription plans, monitoring, the rehearsal and the launch.
- **The Owner report** had no place in the timeline. It is on 14 January, because the working version does not need it.
- **Phone login** fits only if Meta is ready by 5 January. Until then restaurant users sign in with email and password.
- **The phone number box** on the bill appears together with WhatsApp bills, since the number has no other use.
- **There is no spare day inside 25 December to 7 January.** The only buffer is the three days of trying everything. The likeliest to run late are Roles and one Save, AI menu reader, Publishing, and Bills and payments. Delivery orders moves first, then the split bill.
- **The first ten days are for trying, not for real diners:** the restore test, the load test and the native speakers' check come later. If the CA's advice is not there by 30 December, the bill is built for trying only and is corrected before the first restaurant.

### Limits to expect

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
| 24 Dec | Approve this plan and answer the open questions | Every phase 2 task |
| 24 Dec | An AI provider account, a key and a monthly limit. Never paste the key into chat or the repository | AI menu reader |
| 26 Dec | Start the WhatsApp setup with Meta: business account, phone number, payment in rupees, business verification. Ask whether a business without a registered company is accepted, and whether one number may send bills for many restaurants | Phone login, WhatsApp bills |
| 28 Dec | Screenshots of the first menu design (the second by 10 Jan) | Branding and menu designs, Second menu design |
| 30 Dec | A CA's advice on the three bill types, the bill format, numbering, corrections and the tax rate | Bills and payments |
| 30 Dec | One restaurant's UPI ID and two or three phones, an iPhone included | The UPI button test |
| 5 Jan | A test printer; the seller confirms "Server Direct Print" | Kitchen printing |
| 10 Jan | Subscription plans: what each includes, prices, and who may change them | Subscription plans |
| 15 Jan | Native speakers for Kannada, Hindi and Tamil | Wording fixes |
| Before the first restaurant | Short advice on keeping phone numbers | Launch checks |
| Every day | Merge both sessions' work and read two short reports | The next day's tasks |

## Open questions

Each phase 2 question (1 to 15) has a recommendation or a date; none is decided. **Needed by:** 1 to 4 and 11 before 25 December; 6 by 27 December; 5, 7, 8, 12 and 14 by 30 December; 9 and 10 by 5 January; 13 by 10 January; 15 before the first restaurant.

1. **The eight switches.** *Recommended:* for Managers: invite and remove members; change restaurant and bill details. For Staff: change prices; mark dishes sold out; take and confirm orders; cancel an ordered item; make bills and mark them paid; see the day's sales. All on at the start, except the day's sales for Staff.
2. **Does accepting a change also put it live?** *Recommended:* two buttons for Menuly, "Accept" and "Accept and publish", so several changes can go live together.
3. **May the Menuly person who typed something also accept it?** *Recommended:* yes, for a Platform Owner and a Menuly Admin, with their name recorded. The team is too small for a second person each time.
4. **May the team record a diet or allergen confirmation given by phone or WhatsApp?** *Recommended:* no, only an Owner or Manager in the app. Until then the menu says the information is not provided.
5. **Which tax rate goes on a GST bill?** *Recommended:* a rate per restaurant, typed in at onboarding after the CA confirms it. Ordering can be switched on only when the menu says whether prices include tax.
6. **Dishes with "price on request", and offers.** *Recommended:* diners cannot order a price-on-request dish by phone; staff add it and type the price. An offer price counts while the offer is valid. The price is fixed when the order is sent.
7. **In a split bill, who pays for dishes staff entered by hand?** *Recommended:* staff pick one of the phones, or leave them on a separate part paid at the counter. Each part is its own numbered bill.
8. **A bill made with a mistake.** *Recommended:* an Owner or Manager cancels it with a reason, its number stays used, and a new bill gets the next number. The CA confirms this.
9. **Restaurant users without an email.** Invitations go to a phone number, but WhatsApp is only for bills and login codes, and reports go by email. *Recommended:* the inviter gets a link to share themselves, and only the invited number can sign in with it. Reports and Menuly's comments always show in the dashboard, and also go by email when there is one.
10. **Limits for login codes and a forgotten PIN.** *Recommended:* a code lasts 10 minutes; 5 wrong codes or PINs lock the login for 15 minutes; at most 5 codes per hour for one number. The Menuly team resets a PIN, or gives a one-time code, after calling the person back on their registered number.
11. **AI provider.** An earlier decision asks for a comparison of providers first; two days leave no room for it. *Recommended:* use the one provider whose account the founder opens, test it on five real menus during the task, and compare others only if the result is poor.
12. **The automatic pause on day 30 at a restaurant that takes orders.** *Recommended:* pause at 5 in the morning, never during service, and let staff finish open bills.
13. **Who edits the subscription price?** An earlier decision lets a Menuly Admin edit it; the permission table and the code allow only the Platform Owner. Closes with the subscription plans (10 Jan).
14. **Bill numbers after a restore.** If the server is restored from a backup, up to one hour of bills is missing, and their numbers could be given out again. *Recommended:* bills after a restore start a new series with its own letter, so no number repeats. The CA confirms this.
15. **Support while restaurants take orders.** Support ends at 9 in the evening and is closed on Sundays, when restaurants are busy. *Recommended:* keep the hours for the first restaurant; outside them, the restaurant calls the founder when orders or bills stop, and goes on by hand meanwhile.
16. **Seven proposed working rules** from Approvals: accept or reject them ([doc 13 §8](13-development-workflow-and-tooling.md#8-quality-ratchet)).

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
| — | Offline ordering | `offline-ordering.md` |
| — | Second menu design | `second-menu-design.md` |
| — | Owner report | `owner-report.md` |
| — | Kitchen printing | `kitchen-printing.md` |
| — | WhatsApp bills | `whatsapp-bills.md` |
| — | On-site photo shoots | `on-site-photo-shoots.md` |
| — | Subscription plans | `subscription-plans.md` |
| — | Wording fixes | `wording-fixes.md` |

Phases of a task: Plan, Build, Review and close.
