# ADR-005 — Postgres-backed job queue

**Status:** Accepted (2026-12-11, R25). **Founder-confirmed:** Redis only on a demonstrated need (D-60); background processing only where needed (doc 03 §1). **Technical recommendations [R]:** the queue library (River) and the job list.
**Detail:** [`../03-system-architecture.md`](../03-system-architecture.md) §9.

## Context
The product needs a modest amount of asynchronous work: image validation and renditions, publishing and fast-update renders, offer windows, emails, the daily price digest, trial dates, reconciliation and reports. Adding a broker would add cost and an extra system to run.

## Decision
- Jobs run on a PostgreSQL-backed queue (`riverqueue/river`) **[R]** in the worker task.
- Jobs are enqueued in the same transaction as the change that causes them, so a committed change always has its job and a rolled-back change never does.
- Unique and debounced jobs (for example one fast-update render per restaurant, 5 s debounce) and periodic jobs (reconciliation, reports, the price digest, trial dates) use the queue's own features.
- Failed jobs are visible in the admin dashboard with retry and discard.

## Consequences
- No Redis or external queue to provision or pay for; one backup covers data and jobs.
- Queue load adds to the database; the job volume of the pilot is small, and doc 03 §16 names the trigger to revisit (Postgres jobs insufficient).

## Alternatives considered
Redis-based queue (rejected without demonstrated need, D-60); Amazon SQS (rejected: no transactional enqueue with the database change).
