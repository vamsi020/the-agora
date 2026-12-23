---
id: 006-explicit-partial-and-final-suppressed-snapshot-lifecycle
title: Explicit partial and final suppressed snapshot lifecycle
status: proposed
source: documented
date: 2026-12-22
---

## Context

A single suppressed snapshot state could not distinguish a retryable current suppressed week from an immutable finalized suppressed week, which would make Pulse history and worker finalization ambiguous.

## Decision

Use four Town lifecycle states: partial, final, suppressed_partial, and suppressed_final. Pulse maps both suppressed states to public state=suppressed and exposes is_final separately. Immutability triggers cover final and suppressed_final. This detailed contract is proposed with the draft specs for approval.

## Alternatives considered

- **One suppressed state** — rejected because current retry and final immutability cannot be determined safely.
- **A separate is_final column** — viable, but rejected to avoid redundant lifecycle fields and conflicting state combinations.

## Consequences

- Worker planning, trigger enforcement, API mapping, and UI history have explicit behavior for every suppressed week.
- Migrations and tests must cover all four states; public suppressed responses still omit totals, sentiment, themes, and volume.
