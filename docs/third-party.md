# Third-party assets and provenance

All third-party assets must have recorded provenance and a compatible license before inclusion.

## Natural Earth

If geographic boundary or region data is added, it must be sourced from Natural Earth under the public-domain terms published by Natural Earth, with its source URL and downloaded revision recorded here. No unreviewed geographic dataset may be copied into the repository.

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
