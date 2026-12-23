# Agora mobile scaffold

This package implements privacy-first region onboarding and the memory-only reflection Write flow over the anonymous session/submission API, with native secure-storage, coarse-location, and screen-protection adapters.

## Scope

- Exact spec-004 `HttpClient` API for region catalog/resolution, anonymous sessions, submissions, and receipt reconciliation.
- Strict typed region, session, submission, receipt, and safe-problem DTOs.
- Explicit onboarding/write events and states, plus the accessible Write screen/controller in `lib/features/write/`.
- Memory-only draft and immutable normalized submission snapshot, pending UUID persisted before send, anonymous in-memory sessions, duplicate-tap prevention, and receipt reconciliation for uncertain 409/429/timeout/5xx outcomes.
- Rationale-first, one-shot approximate-location onboarding with offline manual-country fallback, searchable bundled catalog, and fail-closed region persistence.
- Immutable, normalized in-memory submission snapshots for byte-equivalent retries; confirmed stale-catalog 404 recovery uses a fresh UUID only after receipt reconciliation.
- Typed MethodChannel secure-storage, coarse-location, and screen-protection adapters, plus in-memory fakes.
- Android AES-256-GCM storage envelopes backed by a non-exportable Android Keystore key; iOS non-synchronizable Keychain storage.
- One explicit coarse-location request with a native 10-second timeout and no background/precise permission.
- Fail-closed HTTPS configuration; production certificate trust uses platform stores.
- Synthetic fixtures and residue/platform-baseline scans.

The persistent storage port permits only `region_preference` and `pending_receipt`. Drafts, session tokens, coordinates, and reflection content are memory-only. Native storage failures are returned as safe `PlatformAdapterException` values; callers must disable persistence-dependent submission rather than use plaintext fallback storage. The package has no device identity, quota, or HMAC compatibility surface.

## Native boundaries and failures

- Android uses `agora_secure` SharedPreferences for encrypted envelopes only. A hardware-backed key is preferred by Keystore where the device supports it, but this code does not require hardware-backed storage and therefore does not claim every device is hardware-backed. `agora_secure.xml` is excluded from backup/device transfer rules.
- iOS uses Keychain `AfterFirstUnlockThisDeviceOnly` items with synchronization disabled. This-device-only excludes backup portability; real-device Keychain behavior remains a release smoke test.
- Location permission is declared coarse/when-in-use only. The welcome screen is side-effect free: it never requests permission. After the user chooses approximate location, an in-app rationale appears and a second explicit action invokes the native one-shot adapter. Denial, timeout, offline resolution, 404, 409, 429, and 503 all return to the searchable manual country list with no automatic retry. Android never requests fine/background location. iOS may surface the one system prompt for the explicit request.
- Android `FLAG_SECURE` protects sensitive windows from supported screenshot/recents capture. iOS overlays a neutral view while the scene is inactive for supported app-switcher captures. Neither is a universal guarantee for every OS/vendor or third-party keyboard.

## Field Notes design foundation

`lib/design/agora_design.dart` exports the approved light/dark tokens, Source Serif 4/Inter type roles, spacing geometry, reduced-motion theme, safe-area 600dp page layout, 48dp controls, paper cards, and text-first loading/error/privacy-suppressed states. These primitives do not contain feature or API behavior.

The intended font families are declared by name but are not bundled yet because approved release binaries and license hashes were unavailable. Platform fallback fonts are temporary. Follow `../docs/third-party.md` before adding assets or enabling the Flutter font declaration; do not add unverified downloads.

Accessibility is tested at 320dp width with 100% and 200% text scale in light and dark modes. Focus is keyboard-operable, state messages include semantic labels, and motion tokens become zero duration when reduced motion is requested. Onboarding uses scrolling rather than truncation for the privacy and rationale copy.

## Region catalog onboarding

`assets/regions/regions.json` contains the geometry-free `catalog_version`, ISO alpha-2 code, and display name used for offline manual selection. The canonical server geometry/catalog implementation is not present in this branch, so the checked-in deterministic fixture is derived from the synthetic spec-004/mobile API fixture and contains Canada and the United States at catalog version 1. It is not a claim of production catalog completeness and must be replaced through a CI-compared generator when the canonical source lands. Online `/v1/regions` may refresh a newer valid catalog in memory; failures leave the bundled catalog available.

A selected country is persisted only as `region_code` plus `catalog_version` through the allowlisted secure-storage port. Coordinates, query text, permission timestamps, and placemarks are not persisted. A storage read/write failure disables continuation and never falls back to plaintext storage. Once onboarding is complete, bootstrap checks `pending_receipt` without authentication: accepted becomes a transient server-week receipt, 404 clears the marker and opens an empty editor, and inconclusive lookup keeps only Check status available. Accepted receipts are never persisted. Drafts, sessions, and bearer tokens are process-memory only and process death offers no draft recovery. Settings requires the future-only warning before a country change and a fresh explicit rationale/action before approximate re-resolution.

## Toolchain and configuration

Use Flutter 3.50.4 / Dart 3.14.4 or a compatible pinned project toolchain. Android minimum is API 23 and iOS minimum is 13.0.

`AGORA_API_BASE_URL` is compile-time configuration:

```sh
flutter run --dart-define=AGORA_API_BASE_URL=https://127.0.0.1:8443
```

The URL must be an absolute HTTPS origin with no path, credentials, query, or fragment. Development CA trust belongs only in local debug simulator/emulator/platform configuration. Release configuration has no trust-all callback or cleartext exception.

## API client boundary

`lib/api/agora_api_client.dart` implements `AgoraApiPort` and owns the spec-004 HTTP shapes as narrowed by the anonymous-session decision. All requests send `Cache-Control: no-store`; connect, region/session/receipt, and submission timeouts are 5, 10, and 15 seconds. Anonymous session creation sends an empty body with no identity or `Authorization` header. Receipt lookup is also unauthenticated. Submission requires a caller-held bearer and retries an identical frozen UTF-8 payload once after a `SESSION_INVALID` response; only the refreshed token is retained in the in-memory `AgoraSessionStore`. Safe `application/problem+json` fields and `Retry-After` are mapped into `AgoraApiException`; no request or response bytes are included in errors or logs.

The concrete transport delegates release TLS validation to platform trust stores. Debug fixtures may inject a `SecurityContext` into a test-only `HttpClient`; there is no production certificate bypass path. `WriteController` owns UI transitions and pending-receipt persistence; the API client owns transport/status decoding. A frozen-byte API capability guarantees idempotent retries use the exact UUID and normalized payload reviewed by the user.

## Verification

CI parity uses Flutter 3.38.5 / Dart 3.10.4 because Flutter goldens are renderer-sensitive:

```sh
flutter --version
dart format --output=none --set-exit-if-changed .
flutter analyze
flutter test
flutter test test/integration_flows/public_flows_test.dart
flutter test integration_test/public_flows_test.dart # requires a connected Android/iOS target
```

Regenerate intentional visual baselines only with the CI SDK, then review the image diff and verify unchanged UI under a newer SDK:

```sh
flutter test --update-goldens test/design_test.dart
flutter test --update-goldens --dart-define=AGORA_GOLDEN_FLUTTER=3.50 test/design_test.dart # 3.50 SDK
```

Do not add broad pixel tolerance to hide cross-SDK rendering differences. Goldens in `test/goldens/` are renderer-versioned: CI's exact 3.38.5 images end in `_3.38.png`; forward-compatible 3.50 images end in `_3.50.png`. Flutter 3.50.4 must run `flutter test --dart-define=AGORA_GOLDEN_FLUTTER=3.50`.

The host suite in `test/integration_flows/` drives `AgoraScaffold` and public controls for manual, repeat, unknown, recovery, and settings flows. The native `integration_test/` copy is the device contract. A machine without an Android/iOS runtime can verify the host suite but must report native integration as unavailable; it is a release gate, not a passing result.

Run `../scripts/verify-mobile-release.sh` from the repository root for the repeatable 3.38 release checks. `FLUTTER_BIN` may point at a pinned SDK binary; the script intentionally fails closed when no native runtime is connected for its optional device step.

## Release gates

- Replace the synthetic two-country catalog with a deterministic generator using the canonical server catalog source, and add CI byte equality.
- Bundle approved Source Serif 4 and Inter binaries only after recording version, URL, SHA-256, copyright, OFL text, and any modifications in `docs/third-party.md`; the current platform fallbacks are not a release font implementation.
- Run the native integration suite on Android and iOS and smoke-test Keychain/Keystore, app switcher, keyboard/screenshot behavior, permissions, and trusted-LAN TLS on real devices.
- Treat all five public-flow host tests as CI-required. Native runtime unavailability must be documented for the build and blocks release sign-off.
