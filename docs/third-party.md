# Third-party assets and provenance

All third-party assets must have recorded provenance and a compatible license before inclusion.

## Natural Earth

The checked-in region source is Natural Earth **1:50m Admin-0 Countries 5.1.1**, archive `ne_50m_admin_0_countries.zip`, URL <https://naturalearth.s3.amazonaws.com/50m_cultural/ne_50m_admin_0_countries.zip>, ZIP SHA-256 `5fed433373581fa648920435f937d95f2d3c0200e067409c6478dcdf1b853139`, under Natural Earth's public-domain terms. `regions/catalog.json` records the reviewed ISO 3166-1 alpha-2 crosswalk and manual-only features; `regions/README.md` records normalization and generation. The normalized geometry is an immutable review anchor and no source is fetched at runtime.

## Region catalog

`mobile/assets/regions/regions.json` is currently a two-country synthetic development fixture, not a production catalog. **Public release is blocked** until a canonical server-owned, geometry-aware catalog source exists and a deterministic generator creates the bundled asset with CI byte-equality verification. Preserve catalog versioning so a changed mobile catalog cannot silently reuse stale submission metadata.

## Fonts

Agora Field Notes declares the **Source Serif 4** display family and **Inter** body family. Both are distributed upstream under the SIL Open Font License 1.1. No font binary is currently bundled because approved versioned assets were not available in the build environment; Flutter uses its platform fallback fonts until provenance is complete. This is a temporary asset setup, not a claim that the fallback files are Source Serif 4 or Inter.

Before bundling the intended fonts, obtain official release assets from the font projects, place the approved `.ttf`/`.otf` files under `mobile/assets/fonts/source-serif-4/` and `mobile/assets/fonts/inter/`, and place the upstream OFL text beside each family. Then record in this file:

- upstream project and release URL;
- exact upstream version/tag and SHA-256 digest of each binary;
- copyright holder named in the upstream metadata;
- license file digest and any subsetting/modification performed.

The `pubspec.yaml` font declaration must only be enabled when those files and records are present. Unreviewed downloads, renamed system fonts, and arbitrary font binaries are prohibited.

Upstream font project provenance: <https://github.com/adobe-fonts/source-serif> and <https://github.com/rsms/inter>. License: SIL Open Font License 1.1, <https://openfontlicense.org/>.

## Dependencies

Go modules, Docker base images, Flutter packages, GitHub Actions, and future provider SDKs are dependency inventory items and must be locked or pinned. A dependency is not approved merely because an automated scan passes; incompatible provenance or license terms require maintainer review.

Issue 4 directly requires `golang.org/x/text` v0.45.0 for Unicode NFC and `golang.org/x/net` v0.65.0 for IDNA hostname validation. Both are Go-team modules distributed under the BSD-style Go license; `go.mod` records the direct requirements and `go.sum` records their exact module and `go.mod` provenance hashes. The `x/net/idna` import is a direct runtime dependency, not an incidental indirect module. The versions were selected from the Go module proxy version inventory (`go list -m -versions`) and resolved through their canonical `golang.org` module paths; neither module performs network I/O for the scrubber.
