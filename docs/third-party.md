# Third-party assets and provenance

All third-party assets must have recorded provenance and a compatible license before inclusion.

## Natural Earth

The checked-in region source is Natural Earth **1:50m Admin-0 Countries 5.1.1**, archive `ne_50m_admin_0_countries.zip`, URL <https://naturalearth.s3.amazonaws.com/50m_cultural/ne_50m_admin_0_countries.zip>, ZIP SHA-256 `5fed433373581fa648920435f937d95f2d3c0200e067409c6478dcdf1b853139`, under Natural Earth's public-domain terms. `regions/catalog.json` records the reviewed ISO 3166-1 alpha-2 crosswalk and manual-only features; `regions/README.md` records normalization and generation. The normalized geometry is an immutable review anchor and no source is fetched at runtime.

## Fonts

No bundled font is currently used. If a font is bundled later, it must use the SIL Open Font License, include its OFL text, and record the font family, upstream URL, version/hash, author, and modifications in this document.

## Dependencies

Go modules, Docker base images, Flutter packages, GitHub Actions, and future provider SDKs are dependency inventory items and must be locked or pinned. A dependency is not approved merely because an automated scan passes; incompatible provenance or license terms require maintainer review.

Issue 4 directly requires `golang.org/x/text` v0.45.0 for Unicode NFC and `golang.org/x/net` v0.65.0 for IDNA hostname validation. Both are Go-team modules distributed under the BSD-style Go license; `go.mod` records the direct requirements and `go.sum` records their exact module and `go.mod` provenance hashes. The `x/net/idna` import is a direct runtime dependency, not an incidental indirect module. The versions were selected from the Go module proxy version inventory (`go list -m -versions`) and resolved through their canonical `golang.org` module paths; neither module performs network I/O for the scrubber.
