---
id: 005-agora-flutter-check-in-and-secure-local-state
title: Agora Flutter check-in and secure local state
status: draft
issue: 5
created: 2026-12-22T23:50:44.084Z
updated: 2026-12-23T20:37:25.875Z
---

# Agora Flutter check-in, location onboarding, and secure local state

## Problem

The mobile app must make a sensitive reflection easy to submit without persistent drafts, identity linkage, precise-location collection, duplicate submissions, or uncertain post-crash behavior. It also needs a bespoke visual system rather than stock Material 3 while remaining accessible on iOS and Android. Agora allows unlimited reflections per UTC week (ADR 009), so the client must not impose a weekly quota, store an install identity, or lock Write after an accepted submission.

This specification consumes the updated cross-spec contracts: spec 001 and spec 004/ADR 009 supersede the pre-migration identity model in ADR 003 and the stale baseline prose of specs 002/003. Mobile implementation is blocked until migration `000002_unlimited_submissions` and the anonymous-session API contract are deployed; the client must not be compatible with the obsolete install-header or weekly-limit API.

## Goals

- Implement the custom Agora Field Notes foundation and the Write, onboarding, accepted, and settings surfaces.
- Store only a coarse region/catalog preference and a pending receipt UUID in platform secure storage; keep drafts, coordinates, session tokens, transport state, and raw submission payloads in memory only.
- Offer explicit one-time approximate-location resolution with manual country fallback and no background or precise tracking.
- Implement validated, confirmed, idempotent submission and receipt reconciliation for offline, timeout, process-death, rate-limit, and error outcomes with no weekly quota.
- Provide accessible light/dark, dynamic-type, screen-reader, reduced-motion, loading, error, uncertain, and accepted states.

## Non-goals

- Pulse dashboard/trend rendering (spec 007), AI inference, local PII scrubbing, accounts, push notifications, public feeds, social actions, or reflection edit/delete.
- Per-install identities, weekly pseudonyms, per-week submission caps, weekly-limit UI states, or a persisted accepted/weekly marker.
- Continuous/background location, fine-location permission, IP geolocation, third-party geocoding, analytics SDKs, advertising identifiers, or crash-report content.
- Persisting drafts, session tokens, precise coordinates, payload hashes, raw reflections, accepted receipts, or identity values in preferences, files, logs, keyboard suggestion data, or backups.
- Third-party runtime Flutter plugins for storage, location, HTTP, or screen protection; cleartext HTTP; release-build certificate-validation bypass.

## Data model and storage contract

### Project layout

- **mobile/lib/design/** — agora_colors.dart, agora_typography.dart, agora_spacing.dart, agora_theme.dart, and shared Field Notes widgets.
- **mobile/lib/core/secure_storage.dart** — narrow platform secure-storage port and allowlisted keys; implemented by a native method channel, not a third-party plugin.
- **mobile/lib/core/session_store.dart** — memory-only bearer token/expiry.
- **mobile/lib/core/platform/** — native channel clients for secure storage, one-shot coarse location, and Android screen protection; each is a typed Dart port with fake test implementations.
- **mobile/lib/api/agora_api_client.dart** — regions/resolve/session/submission/receipt methods from spec 004 over a Dart `HttpClient` transport with a debug-only development CA hook.
- **mobile/lib/features/onboarding/**, **features/write/**, **features/settings/**, and **features/receipt/** — explicit state machines, screens, widgets, confirmation, recovery, and accepted receipt.
- **mobile/assets/regions/regions.json** — generated catalog projection (catalog_version + sorted code/name entries only) from the shared root source; CI regenerates and fails on diff.
- **mobile/assets/fonts/** — Source Serif 4 display and Inter body fonts with SIL OFL license files and provenance in NOTICE/docs/third-party.md.
- **mobile/integration_test/** — grant/deny/manual/submit/retry/process-death/offline flows using synthetic data.
- **regions/** (repository root, shared with spec 004) — canonical `regions/catalog.json` and API-only geometry/source metadata under `regions/geometry/`; the generator emits both `internal/region/catalog.gen.json` and `mobile/assets/regions/regions.json`, and CI verifies no diff.

### Persistent local allowlist

Only these values may survive process death, all through the secure-storage port:

1. **region_preference:** coarse ISO 3166-1 alpha-2 country code + catalog_version only. No latitude, longitude, placemark, address, or permission timestamp.
2. **pending_receipt:** random submission UUID only, written after the user taps "Submit reflection" immediately before the submission request and cleared after a definitive acceptance, not-found reconciliation, or definitive rejection.

Session token/expiry, draft text, normalized text, coordinates, accepted receipt view state, and request payloads are memory-only. There is no install UUID and no accepted_receipt.

### Native secure storage

- **iOS:** Keychain service `com.vamsi020.agora.secure` with accounts `region_preference` and `pending_receipt`, `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`, `kSecAttrSynchronizable = false`; no iCloud Keychain sync and no non-Keychain file copy. App data files and backups must not contain these values.
- **Android:** SharedPreferences file `agora_secure` whose values are encrypted with a non-exportable AES-256-GCM key in Android Keystore (no third-party Flutter plugin); app backup/data-extraction rules exclude `shared_prefs/agora_secure.xml`. No plaintext fallback preferences.
- The Dart port exposes only typed operations: read/write region preference, read/write pending receipt, and clear pending receipt. It has no generic "write arbitrary sensitive string" API used by feature code. Storage read/write failure disables submission with a safe error rather than falling back to unencrypted storage.

### API client configuration

- `AGORA_API_BASE_URL` is supplied with `--dart-define` and must be an `https` URL in debug and release; startup fails closed on any other scheme. Defaults are `https://10.0.2.2:8443` for the Android emulator and `https://127.0.0.1:8443` for the iOS simulator; real devices require an explicit trusted-LAN URL.
- Release builds use only platform/default trusted roots and never call `badCertificateCallback` or disable verification. Debug builds may trust a development CA from `--dart-define=AGORA_DEV_CA_PEM` through a `SecurityContext`; that hook is compiled out/fails closed when `kReleaseMode` is true. No cleartext exception is declared.
- Platform minimum baseline: Android API 23+ (target current stable) and iOS 13+; Android declares `ACCESS_COARSE_LOCATION` only and iOS declares `NSLocationWhenInUseUsageDescription`. Manifest/plist checks fail CI if fine/background location or cleartext flags appear.

## Public contracts and boundaries

### Dependency precedence and API gate

- Contract precedence is spec 001 → specs 004/007 as endpoint owners → ADR 009 for identity and quota behavior. ADR 003 is superseded by ADR 009. Stale references in specs 002/003 or the 000001-era repository implementation to install HMACs, weekly pseudonyms, `AGORA_HMAC_SECRET`, `WEEKLY_LIMIT`, or `self.weekly_rate_limits` are not mobile requirements.
- The mobile build and integration suite must target an API with migration `000002_unlimited_submissions` applied. It must not send `X-Agora-Install-ID`, derive a weekly identity, or interpret a weekly-limit response.

### API methods

- `getRegions()` → catalog version + sorted countries (code, English display name); sends no identity data.
- `resolveRegion(latitude, longitude)` → `{region_code, catalog_version}`; coordinates are request memory only and are never logged, cached, or persisted.
- `createSession()` → 201 `{token, expires_at, week_start}`; the request has an empty body and no install header. `week_start` is advisory and does not constrain the 15-minute token lifetime.
- `submit(request)` → `{submission_id, week_start, status}`, 201 for insertion or 200 for byte-equivalent replay. Authorization is exactly `Bearer <token>`.
- `getReceipt(uuid)` → the same receipt or 404 `RECEIPT_NOT_FOUND`. It requires **no session/token** because the unguessable UUID is a capability used after process death.
- Request/response schemas, canonical UUID handling, problem types, status codes, and errors are exactly spec 004. Problems are mapped to fixed app copy; raw server detail/instance values are not rendered.
- Timeouts: connect 5 seconds; catalog/session/receipt 10 seconds; submission 15 seconds. Location resolution is never retried automatically. Session/catalog retries are safe, but submission retry reuses the same UUID and byte-equivalent request unless the one stale-catalog recovery applies.
- Text normalization matches spec 004: Unicode NFC, CRLF/CR to LF, trim, 1–2,000 Unicode code points, reject controls except LF/tab. The client validates but does not scrub substantive text. The counter uses the same count, appears only in the final 100, never truncates, and must match fixtures.

### Client state machines

- **Launch/Recovery:** Start → (pending receipt ? CheckingReceipt : region known ? Editing : Onboarding). CheckingReceipt resolves to transient Accepted, Editing on 404, or StatusUnknown on timeout/connection loss/429/5xx. It sends no session authorization.
- **Write:** Editing → Confirming → Submitting → Accepted. Editing may transition to Offline, ValidationError, or LocationRequired. Submitting may transition to Accepted, StatusUnknown, or safe Error. Accepted is per-attempt and offers “Write another reflection” and Pulse; there is no weekly lock.
- **StatusUnknown:** Retry and Check status never silently create a new UUID. Retry while alive uses the byte-equivalent normalized submission snapshot. After process death, only Check status is possible because no draft/payload survives.
- Once a submission may have reached the server, pending UUID remains authoritative until accepted, not found, or definitively rejected.

### HTTP outcome mapping

| Server outcome | Client behavior |
| --- | --- |
| 200/201 accepted or receipt accepted | Validate exact receipt shape and matching UUID; clear pending and draft; show server `week_start`. |
| 404 RECEIPT_NOT_FOUND on receipt lookup | Clear pending and return to Editing. Retain draft if alive; after death start empty. A retention-deleted receipt is indistinguishable from unknown. |
| 400 VALIDATION_ERROR, 413 BODY_TOO_LARGE | Clear pending for a definitive submission rejection; retain draft and show safe field/general copy. Malformed client receipt UUID is a safe defect error. |
| 401 SESSION_INVALID on submit | Discard memory token, create one anonymous session, and retry the identical submission once. A second 401 is safe retryable Error; pending remains. |
| 404 REGION_NOT_RESOLVED, 409 REGION_AMBIGUOUS, 503 RESOLVER_UNAVAILABLE on resolve | Discard coordinates and open the bundled manual list with fallback copy. |
| 409 REGION_CATALOG_STALE on submit | Refresh catalog once. If the country exists, update only catalog version and retry once with same UUID/text. If absent, retain draft, clear region, and select again. Before a fresh UUID, reconcile the original UUID to avoid duplicating an already accepted request. |
| 409 SUBMISSION_CONFLICT | Clear pending, retain draft, show safe mismatch error; a later confirmed attempt uses a new UUID. |
| 429 NETWORK_LIMIT | Preserve operation state and UUID; honor positive integer Retry-After without a tight loop. 429 is neither acceptance nor definitive rejection. |
| 503 SCRUBBER_UNAVAILABLE/STORAGE_UNAVAILABLE; timeout/connection loss; other 5xx | After submit send, enter StatusUnknown with draft and pending; before send, keep draft in Offline/safe Error. |
| Untrusted TLS certificate/verification failure | Safe Error; never cleartext, trust-all, or alternate-host fallback. |

## Behavioral invariants and state transitions

1. **First launch:** show privacy/region onboarding before Write. No OS permission prompt appears without preceding rationale and explicit action.
2. **Approximate location:** request only when-in-use/coarse permission and one balanced-power/reduced-accuracy fix, with a 10-second platform timeout. Send one HTTPS resolution request, retain only country/catalog version, discard coordinates, and perform no background/periodic/automatic retry.
3. **Denial/failure:** denial, timeout, offline resolution, ambiguous/outside result, resolver 429/503 leads to manual selection with “No problem—choose your country manually. Approximate location is optional.” Coordinates are discarded.
4. **Manual catalog:** bundled generated catalog supports offline selection; online refresh may update it. Every selection persists only code + version. The deterministic generator emits no geometry to mobile.
5. **Region change:** require confirmation: “Changing country affects future reflections only. Reflections you already submitted stay in their original country.” It never moves accepted data or affects a quota; re-resolution requires explicit action.
6. **Draft lifecycle:** draft is process memory only, including while backgrounded, and is lost on process death/OS termination. State restoration/autofill/suggestions do not capture it where controllable. Show “Drafts stay in memory and disappear when Agora closes.”
7. **Submission attempt:** normalize/validate → ensure region → confirmation with UTC-week context and “This cannot be edited or deleted.” On Submit generate one canonical lowercase UUIDv4, snapshot the normalized byte-equivalent request, persist pending UUID, obtain an in-memory anonymous session, and send exactly that request. Cancel writes nothing; duplicate taps are disabled.
8. **Session lifecycle:** sessions are memory-only, valid per server `expires_at`, and may cross Monday. Refresh once on 401. Never persist a token or create install/session association.
9. **Definitive success:** accepted submit/receipt response must contain the same UUID and `accepted`; clear pending/draft, show server week, and offer Write another/Pulse. Accepted is not persisted and does not lock Write.
10. **Uncertain failure:** after-send timeout, connection loss, 429, or 5xx preserves pending and in-memory snapshot/draft. Retry resubmits exactly the snapshot; Check status calls the unauthenticated receipt endpoint. UI never claims acceptance or non-acceptance from uncertainty.
11. **Receipt reconciliation:** accepted shows receipt; 404 clears pending and permits Editing; inconclusive failure remains StatusUnknown. Pending state gates Write at restart. 404 is also possible after 30-day retention and cannot recover prior content.
12. **Stale catalog:** server catalog validation precedes replay, so an old request may already be accepted. Reconcile the original receipt before a fallback creates a fresh UUID. The allowed retry preserves UUID and normalized text while updating only a still-valid catalog/region pairing.
13. **No weekly state:** no install UUID, weekly pseudonym, quota, accepted receipt, or week lock. Multiple accepted submissions in one UTC week are normal; server receipt week is authoritative.
14. **Sensitive UI:** no reflection, coordinate, token, or receipt UUID appears in semantics, analytics, docs screenshots, logs, or reports. Android FLAG_SECURE, supported app-switcher protection, and non-persistent input behavior complement the storage contract.

## UX and interaction nuances

### Agora Field Notes tokens

- **Light:** background #F7F3EA; surface #FFFDF8; primary text #17242B; muted text #5D6A70; civic teal #0F6B5C; amber #D88A2D (decorative/large warnings only); error #A43B3B; border #D8D2C4.
- **Dark:** background #111A1D; surface #182428; primary text #F2EEE5; muted text #A8B4B8; civic teal #63C5B2; amber #E5AA5B; error #F0A3A3; border #334248.
- Text contrast must be ≥4.5:1 and large text/icons/focus indicators ≥3:1 in every pairing used. Color never solely communicates error, sentiment, or state.
- Source Serif 4 display: 32/40, 24/32, and 20/28 styles. Inter body: 16/24, caption 14/20, and medium 16/20 button label. Support platform text scaling to at least 200% without clipped content or lost actions; use scrolling rather than truncating privacy text.
- Flat paper cards use 16dp radius, 1dp border, and zero elevation; buttons use 12dp radius. Page margins 24dp, spacing grid 16dp, maximum content width 600dp, minimum touch target 48dp, safe-area support, visible focus, logical semantics/focus order, and reduced-motion behavior. Standard transitions are 160 ms; disable nonessential animation when requested.

### Shell and screens

- **App shell:** two bottom tabs, Write and Pulse, with a settings action available from both app bars; onboarding and CheckingReceipt appear before the tabs; maximum width 600dp; safe areas and focus order preserved.
- **Onboarding:** a quiet Field Notes welcome, three plain-language privacy facts (no public individual feed, memory-only drafts, coarse country + 30-day scrubbed retention, unlimited reflections with no weekly cap), and two equal-prominence choices: Use approximate location / Choose country manually.
- **Write:** custom bottom tab labeled Write; one multiline field with no social chrome; coarse country and current UTC week context; character counter appears only in the final 100 code points; persistent memory/privacy notice; one primary "Review reflection" button. Confirmation is a bottom sheet with finality/week/region and explicit "Submit reflection" action. No weekly-limit banner or accepted lock exists; after an accepted reflection Write starts a fresh empty draft.
- **Submitting:** deterministic progress indicator and disabled duplicate action; no fake AI progress. Offline/StatusUnknown retain the draft and provide accessible Retry/Check status actions.
- **Accepted / receipt recovery:** a simple paper receipt with server-returned week and actions "Write another reflection" and Pulse; no public link, share sheet, individual permalink, or persistent accepted marker. A recovered pending receipt uses the same view after process death.
- **Settings:** region/change action with the updated future-reflections-only copy, privacy/retention explanation, approximate-location re-resolve action, and links to public privacy/security docs. No advertising/analytics toggles because those SDKs are absent.
- Loading skeletons, validation, offline, unknown, accepted, and error states have distinct text/icon treatment and meet screen-reader/focus requirements. No weekly-limit state exists.

## Non-functional requirements and security

- Thin client: no model/runtime weights, federated learning, local database of reflections, or provider credentials. Only the HTTPS API base URL (and debug-only CA PEM) is configured.
- Native platform channels are the only platform integration for secure storage, coarse location, and Android FLAG_SECURE; no third-party runtime Flutter plugins are added. Channel implementations allowlist keys, never log values, and return typed safe error codes.
- Secure storage/backup rules, no sensitive logs, no release TLS bypass, no cleartext, no third-party location/analytics SDK, and explicit permission declarations are release-checklist items.
- Use synthetic integration fixtures; docs screenshots contain invented text only. Third-party fonts/catalog assets require license/provenance checks.
- Performance target: interactive validation locally under 16 ms per typical keystroke on supported devices; network progress never blocks UI rendering. Accessibility and 200% text scaling are merge gates, not polish.
- Residual risks: third-party keyboard behavior, OS screenshot/recent-app behavior outside app control, coarse-region misclassification, local pending receipt cleared by storage reset (server remains authoritative for acceptance), and advisory confirmation week differing from the accepted week if the UTC boundary crosses during submission. Document rather than overclaim. Because there is no weekly quota, repeated submissions by one person can affect aggregate thresholds; this privacy/abuse trade-off is documented in ADR 009.

## Approach and alternatives

Implement ADRs 005 and 009 with explicit state machines, a narrow secure-storage port implemented by native channels, an anonymous session flow, and one-time coarse location resolution. Manual country uses the generated offline catalog from the shared region source; approximate location is a single explicit server resolution. Alternatives rejected: stock Material 3, persistent drafts, install identity or weekly quota, editable submissions with persisted credentials, automatic location on launch, fine/background location, third-party runtime plugins, unlocked Android storage, or debug certificate bypass in release.

## Acceptance scenarios

- [ ] **Happy path / manual Write:** given the 000002 API and a manually selected country, valid synthetic text yields one 201 receipt; draft is cleared, session remains memory-only, pending is cleared, and no text/token/install identity reaches persistence or logs.
- [ ] **Happy path / repeat submissions:** after one accepted reflection, another different reflection in the same UTC week uses a new UUID, is accepted, and leaves Write available with no weekly lock.
- [ ] **Dependency contract:** given an obsolete 000001-era endpoint expecting an install header/weekly limit, the client sends no identity/header and fails through documented safe configuration/protocol behavior rather than adding compatibility identity.
- [ ] **Happy path / approximate location:** explicit rationale plus one coarse fix leaves only country/catalog version persisted; manifests declare no fine/background permission.
- [ ] **Edge / denial and offline:** denial, timeout, ambiguous result, resolver 429/503, or offline resolution leaves the manual catalog usable with the required copy; coordinates are discarded.
- [ ] **Edge / storage inspection:** editing, backgrounding, submission, and process death leave only region_preference and pending_receipt; no draft/token/coordinate/payload/accepted receipt survives.
- [ ] **Failure / uncertain submission:** a timeout after acceptance allows retry/check status with the identical UUID and does not retype or duplicate the reflection while alive.
- [ ] **Failure / process death:** restart with only pending_receipt performs unauthenticated lookup and gates Write until Accepted or 404, without recovering draft text.
- [ ] **Edge / retention-deleted receipt:** a pending UUID whose source row is over 30 days old returns 404; pending is cleared and fresh Editing starts without implying receipt history recovery.
- [ ] **Edge / stale catalog:** for 409 REGION_CATALOG_STALE, the original UUID is reconciled before any new UUID; one refreshed-catalog retry preserves UUID/text if still valid, otherwise draft returns to region selection.
- [ ] **Failure / auth/rate-limit/TLS:** expired session refreshes at most once; 429 preserves pending and honors Retry-After; TLS failure never falls back insecurely.
- [ ] **Edge / accessibility:** light/dark, 200% scaling, screen reader, reduced motion, and small screens preserve contrast, focus, labels, 48dp targets, scrolling copy, and actions.
- [ ] **Failure / secure storage:** Keychain/Keystore failures show safe error and never use plaintext fallback.
- [ ] **Edge / contract parity:** generated catalogs and spec-004 request/receipt/UUID/problem/Retry-After fixtures match exactly.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| Weekly limit/identity | ADR 009 supersedes ADR 003: unlimited reflections, no install UUID/header, weekly pseudonym, weekly lock, or accepted_receipt | confirmed |
| Dependency precedence | Spec 004 + ADR 009 are authoritative over stale 000001-era code/docs/spec 002/003 prose; mobile integration requires migration 000002_unlimited_submissions | confirmed |
| Persistent values | region_preference and pending_receipt UUID only | confirmed |
| Pending timing | Written only after Submit; cancellation writes nothing | confirmed |
| Process-death recovery | Pending UUID permits unauthenticated receipt lookup; no draft/payload/session recovery | confirmed |
| Retention ambiguity | Receipt 404 clears pending and is treated as not found, including after 30-day source deletion | confirmed |
| Week rollover | Server authoritative; session may cross Monday; no client quota or interstitial; Accepted uses receipt week | confirmed |
| Stale catalog retry | Reconcile original UUID first; at most one refresh/retry preserving UUID/text if region remains valid | confirmed |
| Platform integration | Native channels for secure storage, coarse location, and FLAG_SECURE; Dart HttpClient; no third-party runtime plugins; Android 23+/iOS 13+ | confirmed |
| Visual system | Custom Agora Field Notes and Source Serif 4/Inter OFL fonts | confirmed |
| Catalog source | Shared root regions/ source; deterministic API/mobile projections; CI parity gate | confirmed |
| Development TLS | Debug-only CA; release system trust; no bypass/cleartext | confirmed |

No blocking questions remain.

## Subtasks

> **Parallelization:** After 005-1, subtasks 005-2 and 005-3 may run in parallel. After 005-3, 005-4 can start while 005-2 continues. Subtask 005-5 depends on 005-2 and 005-4; 005-6 depends on 005-3 and 005-5. Subtasks 005-7 and the documentation portion of 005-8 begin after 005-5/005-6 integration, with 005-8 as the final convergence gate.

1. **[ ] 005-1 — Freeze mobile contracts, ports, fixtures, and legacy cleanup**
   - **Scope:** Scaffold the Flutter package at the agreed layout and freeze typed DTOs/state events for spec 004 (canonical UUID, session, regions, submit, receipt, problem/Retry-After), normalization and immutable submission-snapshot contracts, the secure-storage/location/screen-protection ports, and error-state taxonomy. Add synthetic fixtures generated from the authoritative spec-004 schemas. Explicitly remove/fail on any mobile install UUID, install header, weekly pseudonym, weekly-limit state, accepted_receipt, or `AGORA_HMAC_SECRET` compatibility surface. Freeze Android API 23+/iOS 13+ and HTTPS/debug-CA configuration contracts; no screen implementation yet.
   - **Touchpoints:** `mobile/pubspec.yaml`, `mobile/lib/core/`, `mobile/lib/core/platform/`, `mobile/lib/api/contracts/`, `mobile/test/fixtures/`, platform configuration stubs, and `.open-factory/specs/005-...md` contract references.
   - **Dependencies:** None; deployment must provide spec 004/migration `000002_unlimited_submissions`.
   - **Review checkpoint:** `yes (freezes shared Dart/native/API contracts and removals consumed by every downstream slice)`
   - **Done check:** **Unit:** `flutter analyze`, `dart format --output=none --set-exit-if-changed .`, and `flutter test` pass; fixture tests cover DTO exact fields, UUID canonicalization, normalization boundaries, problem mapping, and forbidden legacy identifiers. **Black-box:** generated/request fixtures match spec-004 examples with no extra body/header fields; platform/config scans reject legacy install-HMAC and cleartext surface. **Browser/UI:** N/A beyond compile-time placeholders; no user flows are implemented.

2. **[ ] 005-2 — Build Field Notes foundation and accessible primitives**
   - **Scope:** Implement the complete light/dark design tokens, licensed Source Serif 4/Inter setup, typography, spacing, responsive 600dp constraints, 48dp controls, safe-area/focus semantics, paper cards/buttons, loading/error/suppressed-state primitives, and reduced-motion behavior. Do not implement feature state machines or API behavior.
   - **Touchpoints:** `mobile/lib/design/`, `mobile/assets/fonts/`, `NOTICE`, `docs/third-party.md`, and design widget/golden tests.
   - **Dependencies:** 005-1 for package/layout and shared state taxonomy.
   - **Review checkpoint:** `yes (shared visual/accessibility contract used by every feature surface)`
   - **Done check:** **Unit:** `flutter analyze` and `flutter test` cover token values, text-scale layout, contrast calculations, reduced motion, and minimum target/semantic helpers. **Black-box:** asset/license/provenance check confirms OFL files and no missing font references. **Browser/UI:** golden/semantics tests pass in light/dark, 200% scaling, narrow layouts, keyboard/focus navigation, and small-screen fixtures without clipping.

3. **[ ] 005-3 — Implement native secure storage, coarse location, TLS, and screen protection adapters**
   - **Scope:** Implement the allowlisted Keychain/Android-Keystore-backed native channels and typed Dart fakes; enforce only region preference and pending UUID, backup exclusions, safe storage errors, one-shot coarse location with 10-second timeout, Android FLAG_SECURE, and supported iOS app-switcher protection. Implement Dart HttpClient HTTPS configuration with release system trust and debug-only CA hook. Add manifest/plist permissions and fail-closed startup/config validation.
   - **Touchpoints:** `mobile/ios/`, `mobile/android/`, `mobile/lib/core/platform/`, `mobile/lib/core/secure_storage.dart`, `mobile/lib/core/session_store.dart`, `mobile/lib/api/transport/`, backup/data-extraction rules, and fake adapters.
   - **Dependencies:** 005-1.
   - **Review checkpoint:** `yes (crosses Dart/native/platform boundaries and modifies privacy, permissions, persistence, and TLS trust)`
   - **Done check:** **Unit:** Dart port/fake tests plus native tests verify typed operations, no generic storage writer, storage failures, timeouts, permission results, and no token/draft coordinates crossing persistence. **Black-box:** inspect platform source/config and synthetic app data/backups; verify coarse-only permission, TLS-only URLs, no release trust-all, excluded secure storage, and only two allowlisted keys. **Browser/UI:** emulator/device smoke verifies permission dialogs, app-switcher/FLAG_SECURE behavior, and safe storage/TLS errors without sensitive labels.

4. **[ ] 005-4 — Implement the spec-004 API client and memory-only session transport**
   - **Scope:** Build regions, resolve, anonymous session, submit, and receipt methods with exact DTO validation, connect/request timeouts, no-store response handling, fixed problem mapping, 429 Retry-After, one anonymous-session refresh on 401, and exact no-install-header behavior. Keep token/expiry in memory only and reject legacy endpoint shape instead of adapting it. Do not implement Write state transitions or screens.
   - **Touchpoints:** `mobile/lib/api/agora_api_client.dart`, `mobile/lib/api/transport/`, `mobile/lib/api/contracts/`, `mobile/lib/core/session_store.dart`, and contract tests.
   - **Dependencies:** 005-1 and 005-3 TLS/session adapter contracts; can run in parallel with remaining 005-2 UI work.
   - **Review checkpoint:** `yes (HTTP security boundary plus retry/auth behavior and exact external contract)`
   - **Done check:** **Unit:** `flutter test` with a local fake transport covers every spec-004 status/code, timeouts, exact headers/bodies, DTO rejection, expiry, 401 single refresh, Retry-After, and no persisted token. **Black-box:** run against the disposable updated API; assert no `X-Agora-Install-ID`, 43-char token handling, receipt lookup without auth, exact JSON fields, and unchanged retry identity/payload. **Browser/UI:** N/A; verify transport remains non-blocking through a minimal test harness only.

5. **[ ] 005-5 — Deliver generated region catalog and onboarding/manual fallback flow**
   - **Scope:** Integrate the shared deterministic catalog output (version/code/name only), offline country search/selection, first-launch privacy onboarding, explicit approximate-location rationale/action, one-shot resolution, denial/timeout/429/503/manual fallback, and settings-independent initial region persistence. Gate navigation until secure-storage health and region state are known.
   - **Touchpoints:** `mobile/assets/regions/regions.json`, catalog generator consumers/CI, `mobile/lib/features/onboarding/`, `mobile/lib/core/platform/location/`, onboarding widget tests, and `README.md` region setup.
   - **Dependencies:** 005-2, 005-3, and 005-4.
   - **Review checkpoint:** `yes (multi-step consent/location/storage workflow and shared generated catalog boundary)`
   - **Done check:** **Unit:** fixture/state tests cover generator parity, catalog ordering, offline selection, every permission result, timeout, 404/409/429/503 mapping, persistence failure, and repeated-action rules. **Black-box:** CI regeneration produces no diff; platform API observation shows at most one coordinate request and only country/catalog persistence with synthetic locations. **Browser/UI:** widget/integration tests verify rationale-before-prompt, equal manual choice, exact fallback copy, semantics, 200% scaling, light/dark, small screens, and no precise/background permission.

6. **[ ] 005-6 — Implement Write, confirmation, idempotent submit, and uncertain-outcome states**
   - **Scope:** Build memory-only draft/editing, exact local validation/counter, region/week context, confirmation, canonical UUID and immutable normalized snapshot, pending secure write before send, duplicate-tap guard, anonymous-session use, submit 200/201 handling, 401/catalog single recovery, 429/timeout/5xx StatusUnknown, and safe Retry/Check status. Ensure unlimited same-week submissions and no accepted lock/weekly state.
   - **Touchpoints:** `mobile/lib/features/write/`, `mobile/lib/api/`, `mobile/lib/core/secure_storage.dart`, write state-machine and widget tests, and synthetic E2E fixtures.
   - **Dependencies:** 005-2, 005-3, 005-4, and 005-5 for region availability/persistence.
   - **Review checkpoint:** `yes (multi-step stateful/privacy-sensitive workflow with idempotency, retries, and secure pending persistence)`
   - **Done check:** **Unit:** exhaustive state-transition tests cover validation, cancel, storage-write failure, 401 retry, stale catalog, 409 conflict, 429, timeout/5xx, byte-equivalent retry, and repeat same-week submit. **Black-box:** updated-API integration proves one row per UUID, no install header/weekly limit, identical retry behavior, and only pending UUID persisted. **Browser/UI:** widget/E2E tests verify counter, confirmation, disabled duplicate action, Retry/Check status, 200% scaling, semantics, light/dark, and no draft/token in semantics or screenshots.

7. **[ ] 005-7 — Implement launch recovery, accepted receipt, and future-region settings**
   - **Scope:** Gate launch on pending UUID and call unauthenticated receipt lookup; map accepted/404/inconclusive/retention-deleted outcomes; render transient Accepted with server week and Write another/Pulse. Implement settings region-change confirmation and explicit re-resolution, future-only wording, privacy/retention links, and no accepted-week/identity migration. Ensure process death loses draft and session while preserving only pending behavior.
   - **Touchpoints:** `mobile/lib/features/receipt/`, `mobile/lib/features/settings/`, app bootstrap/router, secure-storage port, and recovery integration tests.
   - **Dependencies:** 005-3, 005-5, and 005-6.
   - **Review checkpoint:** `yes (crosses launch/storage/network boundaries and owns process-death recovery/terminal-state gating)`
   - **Done check:** **Unit:** state tests cover accepted, 404, retention deletion, 429, timeout/5xx, malicious/mismatched UUID response, region change, and startup with/without pending. **Black-box:** process-kill/restart test with synthetic API verifies unauthenticated receipt lookup, draft/session absence, pending clearance, and no second UUID for an accepted attempt. **Browser/UI:** recovery/onboarding/accepted/settings flows pass semantics, focus, 200% scaling, light/dark, small-screen, and reduced-motion fixtures.

8. **[ ] 005-8 — Complete mobile E2E, documentation, release checks, and full convergence**
   - **Scope:** Add end-to-end manual, approximate, denial/offline, repeat submit, retry, stale catalog, 401, 429, TLS, storage failure, process death, receipt retention, region-change, and accessibility scenarios. Update README and privacy/API/architecture notes, emulator/real-device TLS, permission strings, font/catalog provenance, residual risks, rollout/rollback, and stale ADR-003-era wording owned by mobile delivery. Run final native real-device and release-config verification.
   - **Touchpoints:** `mobile/integration_test/`, platform smoke scripts, `README.md`, `docs/privacy.md`, `docs/api.md`, `docs/architecture.md`, `docs/third-party.md`, `mobile/README.md`, and issue #5.
   - **Dependencies:** 005-7; all earlier subtasks complete.
   - **Review checkpoint:** `yes (final cross-platform security/privacy convergence and release gate)`
   - **Done check:** **Unit:** from `mobile/`, `flutter analyze`; `dart format --output=none --set-exit-if-changed .`; `flutter test`. **Black-box:** E2E storage/log/backup/network inspection on disposable updated API; verify no text/token/coordinates/install identity, exact 004 contract, TLS-only, coarse-only permissions, and package/dependency scans. **Browser/UI:** Android/iOS `flutter test integration_test` plus real-device Keychain/Keystore, app-switcher, permission, keyboard, 200% scaling, screen-reader, reduced-motion, light/dark, and trusted-certificate smoke checks all pass. Documentation commands and links validate; final full review covers the complete issue-5 diff.

## Test plan

- **Unit / integration (engineer):** normalization/validation parity fixtures, state-transition tests, storage allowlist/backup configuration checks, native-channel fake implementations, HTTP error mapping (including 401 refresh, stale catalog, 429 NETWORK_LIMIT, 409 conflict, 503), idempotent retry payload equality, catalog generation parity, permission delegation, and token/draft memory lifecycle.
- **Black-box contract (qa):** run the app against spec 004 HTTPS contract fixtures and inspect network payloads, persistent app data, logs, and backup exclusions without reading implementation internals.
- **Mobile E2E (qa):** Android/iOS integration tests for manual/approximate onboarding, grant/deny, offline, timeout, process death, receipt recovery, repeat submissions in one week, region change, and accepted state. Add real-device Keychain/Keystore, app-switcher, keyboard, permission, and trusted-certificate smoke checks before release.
- **Visual/accessibility (qa):** golden tests for every token/state at light/dark and 200% text scale; automated contrast calculation; semantics/focus/touch-target checks; reduced-motion verification.
- **Commands after implementation (from mobile/):** flutter analyze; dart format --output=none --set-exit-if-changed .; flutter test; flutter test integration_test with documented Android/iOS devices. No verification is claimed during authoring.

## Documentation impact

Update README Flutter setup/emulator/real-device/TLS instructions, docs/privacy.md local-storage/location/retention table and unlimited-submission wording, docs/api.md client error handling, font/catalog licenses, and permission-string rationale. Remove weekly-limit and install-identity claims from public docs; keep screenshots synthetic and document residual keyboard/location/aggregate-weighting risks.

## Rollout and rollback

Implement and merge mobile work only against the updated spec 004 contract: migration `000002_unlimited_submissions`, anonymous sessions without install headers, unlimited weekly submissions, and no `AGORA_HMAC_SECRET`. Integration tests fail closed if the legacy weekly-identity contract is detected; there is no ADR 003 compatibility mode.

Enable onboarding/Write after migration, HTTPS contract tests, API/mobile catalog parity, and synthetic receipt reconciliation pass. Review exact location strings before release. Client rollback disables Write/location while preserving the narrow allowlist; it never restores install identity, exports drafts, or persists accepted history. Storage key migration is explicit; clearing region preference returns to onboarding. Server migration rollback is separately reviewed and lossy, not a client rollback mechanism.
