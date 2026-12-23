---
id: 007-offline-country-catalog-from-pinned-natural-earth-1-50m-admi
title: Offline country catalog from pinned Natural Earth 1:50m Admin-0
status: accepted
source: documented
date: 2026-12-23
---

## Context

Spec 001 requires an auditable, public-domain offline Admin-0 country catalog so precise coordinates never reach a third-party geocoder. Spec 004 must freeze the dataset, resolution semantics, and a generated country list shared with the mobile client. Natural Earth scales trade boundary accuracy against embedded asset and build size.

## Decision

Use a pinned Natural Earth 1:50m Admin-0 Countries dataset with a checked-in ISO 3166-1 alpha-2 crosswalk and documented source URL, release, license, checksum, crosswalk notes, and catalog_version. The API embeds geometry for deterministic offline point-in-polygon resolution. Mobile and GET /v1/regions receive only a generated code/name list (no geometry). The manual list contains every supported alpha-2 catalog entry. Points in zero mapped polygons return REGION_NOT_RESOLVED; points in multiple mapped polygons or disputed/unmapped/overlapping features return REGION_AMBIGUOUS; both require manual selection rather than a guessed country.

## Alternatives considered

- **Natural Earth 1:110m** — smaller asset but too coarse for small countries, islands, and coastline points.
- **Natural Earth 1:10m** — highest fidelity but a significantly larger embedded and build asset for country-level MVP.
- **Third-party geocoder** — rejected by ADR 002 because it discloses coordinates to another processor.

## Consequences

- The embedded catalog and fixtures are larger than 110m and must be monitored for image/build size.
- Any geometry, name, code, or crosswalk change requires a catalog_version bump, regenerated API/mobile country-list parity check, and resolver fixture tests.
- Disputed boundaries are operational data, not a political position; points there require manual selection.
- Catalog provenance and crosswalk decisions remain auditable in the repository.
