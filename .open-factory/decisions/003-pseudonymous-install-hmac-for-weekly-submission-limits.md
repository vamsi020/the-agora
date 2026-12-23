---
id: 003-pseudonymous-install-hmac-for-weekly-submission-limits
title: Pseudonymous install HMAC for weekly submission limits
status: accepted
source: documented
date: 2026-12-22
---

## Context

MVP must discourage duplicate/submission spam without accounts while preserving unlinkability and the PRD's ephemeral session-token model.

## Decision

Generate a random install UUID in iOS Keychain or Android Keystore-backed secure storage, excluded from backups. Exchange it over HTTPS for a 15-minute bearer session; the API immediately transforms the raw UUID into a keyed HMAC for the current UTC week and never logs or persists the raw UUID. Store only session-token hashes and weekly HMACs in self. Submission rows use unrelated client-generated UUIDs and have no session or install foreign key. Allow one accepted submission per weekly HMAC, with idempotent retries using the same submission UUID. No post-submit edit/delete in MVP.

## Alternatives considered

- **Blinded weekly tokens** — deferred because cryptographic issuance and rotation add substantial MVP complexity.
- **Accounts or persistent user IDs** — rejected as incompatible with the privacy vision.
- **IP-only limits** — rejected because they do not enforce one reflection per participant and create network-identifier retention pressure.

## Consequences

- Reinstalling, restoring a new install identity, or sharing install metadata can bypass or undermine the limit; this residual Sybil risk is accepted and documented.
- HMAC secret rotation occurs at a UTC week boundary; sessions never cross week boundaries.
- Rate-limit rows contain no submission foreign key, so abuse prevention does not create a durable identity-to-reflection link.
