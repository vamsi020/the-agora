---
id: 002-one-time-coarse-location-with-30-day-scrubbed-source-retenti
title: One-time coarse location with 30-day scrubbed-source retention
status: accepted
source: documented
date: 2026-12-22
---

## Context

The user selected approximate location and 30-day scrubbed-text retention instead of a global community and minimal retry-only retention. Location and retained text both increase re-identification and breach risk.

## Decision

Request approximate OS location once, only after explicit user action and rationale. Send coordinates over HTTPS to the Agora API, resolve them offline to a versioned country-level ISO 3166-1 alpha-2 region catalog, and immediately discard coordinates. Never use precise/continuous location, IP geolocation, or a third-party geocoder in MVP. Manual country selection is always available. Raw reflections and coordinates are memory-only; scrubbed reflections remain in self for 30 days. Town stores aggregates only. Suppress region-weeks under 20 submissions and themes under 5, with no verbatim quotes or source IDs.

## Alternatives considered

- **Global-only community** — rejected by the user because it weakens local civic relevance.
- **Continuous or precise location** — rejected as disproportionate tracking and re-identification risk.
- **Third-party reverse geocoding** — rejected because it discloses coordinates to another processor.
- **Admin-1 regions in MVP** — deferred to keep the resolver auditable and suppression effective at early volume.
- **Raw-text or indefinite retention** — rejected; only scrubbed text is retained for a fixed 30 days.

## Consequences

- Country-level communities may be broader than users expect and sparse regions will often show a suppressed state.
- Location permission, resolver accuracy, retention deletion, and output suppression require dedicated tests and documentation.
- Admin-1 granularity requires a new privacy review, dataset decision, and threshold evaluation.
