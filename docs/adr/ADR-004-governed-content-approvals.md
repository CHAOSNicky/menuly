# ADR-004 — Governed content and approvals, including external approvals

**Status:** Accepted (2026-12-11, R25). **Founder-confirmed:** which content is governed (D-10, D-44); "Save Changes & Approve" / "Save as Draft" (D-11); external approvals recorded with evidence by an employee who is never the approver, **except dietary and allergen data, which are approved only in-app by the Owner** (D-12, amended R25); language approval split (D-51); allergen states (D-16). **Technical recommendations [R]:** revision states, review-request batching and the table design.
**Detail:** [`../02-prd.md`](../02-prd.md) §4.3, E6; [`../04-domain-model.md`](../04-domain-model.md) §5; [`../05-database-design.md`](../05-database-design.md) §3.5.

## Context
Owners must stay in control of what is said about their food, especially allergens, while the Menuly team does most of the data entry and many owners prefer to answer on WhatsApp.

## Decision
- Governed content is stored as immutable revisions (`draft → internal_review → owner_review → approved | changes_requested`, plus `superseded`, `discarded`) **[R]**. An item points separately to its approved revision; publication is recorded on the baseline, not on the revision.
- An approval records the approver, the exact approved version (revision ID and content hash), channel, time and, for external approvals, the evidence and the recording employee. The database rejects an external approval without evidence or with the recorder as approver.
- A revision that sets or changes dietary class, attributes, allergen state or allergen codes accepts only an in-app Owner approval (D-12, R25).
- Translations in languages the owner selected are approved by the owner; the rest by Menuly (D-51). Approvals are append-only.

## Consequences
- Every public statement can be traced to an exact approved version and its approver.
- Onboarding needs the Owner to approve allergen data in the dashboard; WhatsApp remains possible for descriptions, photos and other governed content.

## Alternatives considered
Treating the owner's save as approval (rejected, D-11); allowing external approval for allergens with screenshot evidence (rejected in R25: evidence may not show the exact values).
