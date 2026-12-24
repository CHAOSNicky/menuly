# Tables and ordering: implementation plan

## Now

- **Phase:** Plan. Nothing is built. The build starts only after the founder approves this plan.
- **Done:** the rules of the table PIN are approved by the founder (2026-12-24), below.
- **In progress:** the open points of the live orders page and the staff side, one question at a time.
- **Next action:** the founder's answer on Counter access and the Staff switch for orders; then the ways to build it, the design notes and the build tasks.
- **Migrations:** 00043 to 00054 (doc 06 §1.1).
- **Checks:** not run.

**Spec:** doc 06 §1 (row Tables and ordering) and §1.1; doc 02 E15; doc 04 §5.11 to §5.13, §6.3; doc 05 §3.13; D-115, D-121, D-122, D-124 to D-126, D-146, D-147, D-152, D-158, D-170, D-171, D-173, D-176.

## Design notes

### Table PIN (approved by the founder, 2026-12-24)

Answers to points the documents mark as recommendations:

| Point | Answer |
| --- | --- |
| How staff learn that a phone waits | The live orders page plays one sound at once and shows the table, never the PIN |
| Phones waiting for a PIN at one table | At most 4 |
| After a No | The phone may ask the main phone again |
| Wrong PINs | After 5 wrong PINs, that staff member waits 1 minute for that table; a colleague can still enter the PIN |

Rules proposed with them and approved together:

- The sound plays once per table, not once per phone. After "Call the staff" it repeats until someone responds.
- A fifth phone sees "Please ask the staff to take your order". So does a phone whose question went unanswered while 4 others wait.
- Staff clear all waiting phones of a table with one tap.
- The main phone sees one question at a time. A late Yes counts until the PIN is entered.
- An order staff enter by hand opens the table but connects no phone, so the first phone that orders still needs a PIN.
- The waiting row shows the table, the minutes waited and the dishes, with "Enter PIN" and "Clear".

These answers go into the decision register and docs 02, 04 and 05 before the build.

## Evidence

Nothing yet.
