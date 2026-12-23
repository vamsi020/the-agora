# Region catalog source and generation

Agora uses a checked-in, public-domain **Natural Earth 1:50m Admin-0 Countries** catalog for private offline country resolution. Boundaries are operational data, not a political position.

## Pinned provenance

- Release embedded by the archive: `5.1.1`
- Archive: <https://naturalearth.s3.amazonaws.com/50m_cultural/ne_50m_admin_0_countries.zip>
- Distribution: `ne_50m_admin_0_countries`
- License: public domain
- SHA-256 of the unmodified ZIP: `5fed433373581fa648920435f937d95f2d3c0200e067409c6478dcdf1b853139`

[`catalog.json`](catalog.json) is the metadata and reviewed ISO 3166-1 alpha-2 crosswalk authority. It contains 230 supported alpha-2 entries and explicitly records 12 disputed, indeterminate, missing, or non-unique Natural Earth features as manual-only. `ISO_A2_EH` is used as the direct alpha-2 mapping where unambiguous. [`geometry/admin0-multipolygon.json`](geometry/admin0-multipolygon.json) contains all 242 reviewed source features, normalized from SHP/DBF to closed MultiPolygon rings at six decimal places; holes are preserved and antimeridian coordinates remain unmodified.

The source ZIP is intentionally not checked in: its checksum and extracted normalized data are immutable review anchors. The generator never performs network access.

## Generation and invariants

Run from repository root:

```sh
go run ./cmd/regions
```

The hermetic generator writes:

1. `internal/region/catalog.gen.json` — server-only code/name catalog plus MultiPolygon geometry.
2. `mobile/assets/regions/regions.json` — only `catalog_version` and sorted `code`/`name` regions.

Both use UTF-8, LF, two-space indentation, stable field/key order, and a final newline. `catalog_version` starts at 1 and must be incremented for any geometry, name, code, mapping, or dispute-semantics change. CI regenerates and fails on diff. A source is publishable only when state is `checked-in`, version is positive, checksum is complete, regions are unique/sorted, and every mapped source feature has a catalog code.

## Resolution semantics

- Exactly one mapped geometry: return its region.
- No mapped geometry: `REGION_NOT_RESOLVED` and manual selection.
- Multiple mappings, shared/overlapping boundaries, or a manual-only feature: `REGION_AMBIGUOUS` and manual selection.
- Polygon holes are excluded. Antimeridian rings are longitude-unwrapped for containment.
- Resolver failures never expose geometry, coordinates, or raw network addresses.
