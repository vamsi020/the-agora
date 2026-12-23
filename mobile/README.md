# Agora mobile scaffold

This package freezes the Flutter-side boundaries for the anonymous session/submission API. It intentionally contains no feature screens or platform-native storage, location, or screen-protection adapters.

## Scope

- Typed region, session, submission, receipt, and safe-problem DTOs.
- Explicit onboarding/write events and states.
- Immutable, normalized in-memory submission snapshots for byte-equivalent retries.
- Narrow secure-storage, coarse-location, screen-protection, and API ports.
- Fail-closed HTTPS configuration; production certificate trust uses platform stores.
- Synthetic fixtures and residue/platform-baseline scans.

The persistent storage port permits only a coarse country plus catalog version. Drafts, session tokens, coordinates, and reflection content are memory-only. The package has no device identity, quota, or HMAC compatibility surface.

## Toolchain and configuration

Use Flutter 3.50.4 / Dart 3.14.4 or a compatible pinned project toolchain. Android minimum is API 23 and iOS minimum is 13.0.

`AGORA_API_BASE_URL` is compile-time configuration:

```sh
flutter run --dart-define=AGORA_API_BASE_URL=https://127.0.0.1:8443
```

The URL must be an absolute HTTPS origin with no path, credentials, query, or fragment. Development CA trust belongs only in local debug simulator/emulator/platform configuration. Release configuration has no trust-all callback or cleartext exception.

## Verification

```sh
flutter analyze
dart format --output=none --set-exit-if-changed .
flutter test
```
