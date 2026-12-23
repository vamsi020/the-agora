# Approved font asset setup

No Source Serif 4 or Inter binary is bundled in 005-2 because no approved, hash-recorded release asset was available locally. The Flutter design tokens therefore use their declared family names with platform fallback fonts.

Before enabling these fonts:

1. Obtain official release files from the upstream projects listed in `../../../docs/third-party.md`.
2. Add Source Serif 4 display files to `source-serif-4/` and Inter body files to `inter/`.
3. Add each family's unmodified SIL Open Font License 1.1 text beside its binaries.
4. Record release/tag, URLs, copyright holder, binary SHA-256 hashes, license hash, and modifications in `../../../docs/third-party.md`.
5. Enable matching family declarations and asset entries in `pubspec.yaml` only after provenance review.

Do not rename DejaVu, Noto, Liberation, or another system font as either approved family.
