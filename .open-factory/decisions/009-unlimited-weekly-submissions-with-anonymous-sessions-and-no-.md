---
id: 009-unlimited-weekly-submissions-with-anonymous-sessions-and-no-
title: Unlimited weekly submissions with anonymous sessions and no install identity
status: accepted
source: documented
date: 2026-12-23
---

## Context

ADR 003 introduced a persistent random install UUID, a server-side weekly pseudonym HMAC, and a `self.weekly_rate_limits` primary key to enforce one accepted reflection per UTC week. On 2026-12-23 the product owner decided Agora must allow unlimited reflections per week with a simple, straightforward implementation ("no restrictions" per participant per week). Because the install UUID and weekly pseudonym existed only to enforce that cap, keeping them would retain a persistent identifier and schema/API complexity with no product purpose.

## Decision

- Remove the per-install/weekly submission limit entirely. A client may submit any number of reflections in a UTC week; the server remains the sole authority for each submission's `week_start`.
- Remove the install UUID from the Flutter secure-storage contract, remove `X-Agora-Install-ID` from `POST /v1/sessions`, remove `AGORA_HMAC_SECRET`, and remove `weekly_pseudonym` / `week_start` from `self.sessions`.
- Drop `self.weekly_rate_limits` via additive migration `000002_unlimited_submissions`. Sessions become anonymous 15-minute bearer tokens storing only `token_hash`, `created_at`, and `expires_at`; sessions are not bound to a UTC week and may span the Monday boundary.
- Keep `POST /v1/submissions` idempotency by random client `submission_id` + keyed payload HMAC, scrubbing before persistence, and `GET /v1/submissions/{uuid}/receipt`. There is no weekly conflict response; distinct submission UUIDs in the same week all commit. `WEEKLY_LIMIT` / 429 weekly semantics are removed.
- Keep operational abuse protection as in-memory TCP-peer token buckets only (no persisted IP/identity): 20 sessions per 15 minutes, 30 location resolutions per hour, 30 submissions per minute, and 60 receipts per minute, returning `429 NETWORK_LIMIT` with `Retry-After`. These are not per-person quotas.
- Flutter persists only `region_preference` (code + catalog_version) and `pending_receipt` (submission UUID). `install_uuid` and `accepted_receipt` are removed from the storage allowlist; Accepted is per-attempt and offers "Write another reflection" and Pulse. Write is never locked for the week.
- Region-week and theme suppression thresholds remain 20 submissions and 5 distinct assignments; counts are submissions, not distinct citizens.

## Alternatives considered

- **Keep the server limit and only simplify the Flutter client** — rejected by the product owner; does not match the desired unlimited participation.
- **Keep install UUID/weekly pseudonym for rate limiting without the one-per-week key** — rejected as unused persistent identity and extra cryptographic/schema surface.
- **Remove sessions as well as install identity** — rejected for this change; short-lived anonymous bearer sessions and their in-memory creation limit remain the existing submission auth boundary and keep the API surface stable.
- **Remove all rate limiting** — rejected; in-memory transport buckets protect availability without persistence or per-person quotas.

## Consequences

- Multiple submissions by the same person in one week are accepted. Each is a separate scrubbed source row and cannot be edited or deleted; aggregate thresholds count submissions, so a single participant can contribute more weight to a region-week. This Sybil/brigading and representativeness risk is documented rather than hidden; thresholds and privacy review may be revisited.
- Privacy improves: no persistent install identifier exists on device (apart from coarse region preference and an ephemeral pending receipt) or server (apart from session token hashes).
- Migration `000002_unlimited_submissions` is additive after `000001_initial_schema`: drop `self.weekly_rate_limits`, drop `self.sessions.weekly_pseudonym` and `self.sessions.week_start`; down migration is manual and lossy. Spec 006's worker migration is renumbered to `000003_worker_runtime`.
- Remove `AGORA_HMAC_SECRET` from API configuration, Compose, docs, and tests; `AGORA_PAYLOAD_HMAC_SECRET` remains required.
- Affected specs: 001, 003, 004, 005, 006, 007; public docs/README must be updated by their owning implementation tasks.
