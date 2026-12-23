---
id: 005-agora-flutter-check-in-and-secure-local-state
title: Agora Flutter check-in and secure local state
status: approved
issue: 5
created: 2026-12-22T23:50:44.084Z
updated: 2026-12-23T00:14:04.911Z
---

# Agora Flutter check-in, location onboarding, and secure local state

## Problem

The mobile app must make a sensitive weekly reflection easy to submit without turning convenience into persistent drafts, identity linkage, precise location collection, duplicate submissions, or uncertain post-crash behavior. It also needs a bespoke visual system rather than stock Material 3 while remaining accessible on iOS and Android.

## Goals

- Implement the custom Agora Field Notes foundation and the Write/onboarding/settings surfaces.
- Store only an install UUID, coarse region/catalog preference, and minimal non-content receipt metadata in platform secure storage; keep drafts, coordinates, raw install values in transit, and session tokens in memory only.
- Offer explicit one-time approximate-location resolution with manual country fallback and no background/precise tracking.
- Implement validated, confirmed, idempotent submission and receipt reconciliation for offline, timeout, process-death, and weekly-limit outcomes.
- Provide accessible light/dark, dynamic-type, screen-reader, reduced-motion, loading, error, and accepted states.

## Non-goals

- Pulse dashboard/trend rendering (spec 007), AI inference, local PII scrubbing, accounts, push notifications, public feeds, social actions, or reflection edit/delete.
- Continuous/background location, fine-location permission, IP geolocation, third-party geocoding, analytics SDKs, advertising identifiers, or crash-report content.
- Persisting drafts, session tokens, precise coordinates, payload hashes, or raw reflections in preferences, files, logs, keyboard suggestion data, or backups.
- Cleartext HTTP or release-build certificate-validation bypass.

## Data model and storage contract

### Project layout

- **mobile/lib/design/** — agora_colors.dart, agora_typography.dart, agora_spacing.dart, agora_theme.dart, and shared Field Notes widgets.
- **mobile/lib/core/secure_storage.dart** — narrow platform secure-storage abstraction and allowlisted keys.
- **mobile/lib/core/session_store.dart** — memory-only bearer token/expiry.
- **mobile/lib/api/agora_api_client.dart** — regions/resolve/session/submission/receipt methods from spec 004.
- **mobile/lib/features/onboarding/** and **features/write/** — explicit state machines, screens, widgets, and confirmation.
- **mobile/lib/features/settings/** — privacy/region information and explicit region change/re-resolve actions.
- **mobile/assets/regions/regions.json** — generated from the same versioned source as the API catalog; CI checks equality.
- **mobile/assets/fonts/** — Source Serif 4 display and Inter body fonts with SIL OFL license files and provenance in NOTICE/docs/third-party.md.
- **mobile/integration_test/** — grant/deny/manual/submit/retry/process-death flows using synthetic data.

### Persistent local allowlist

Only these values may survive process death, all through the secure-storage abstraction:

1. **install_uuid:** random UUIDv4. iOS Keychain item com.vamsi020.agora.installId with after-first-unlock-this-device-only accessibility, synchronizable=false, and backup exclusion. Android EncryptedSharedPreferences file agora_secure with its master key in Android Keystore; app backup/data-extraction rules exclude this file.
2. **region_preference:** coarse ISO country code + catalog_version only. No latitude, longitude, placemark, address, or permission timestamp.
3. **pending_receipt:** random submission UUID only, written before the submission request and cleared after definitive acceptance/not-found reconciliation.
4. **accepted_receipt:** submission UUID + accepted week_start only, used to render the current-week accepted state after restart. No text, payload hash, region history, session, or identity HMAC.

Session token/expiry, draft text, normalized text, coordinates, and request-scoped copies of the install UUID are memory-only. No RestorationMixin/RestorableTextEditingController state may capture the draft. Disable autofill, suggestions, and personalized keyboard learning where the platform supports it; do not claim control over every third-party keyboard. Hide content in the app switcher with a privacy shield and Android FLAG_SECURE on sensitive screens.

### API client configuration

AGORA_API_BASE_URL is supplied with --dart-define and must use HTTPS in debug and release. Defaults are https://10.0.2.2:8443 for Android emulator and https://127.0.0.1:8443 for iOS simulator; real devices require an explicit trusted-LAN URL. Development certificate SANs cover the selected host. Trust is configured only in debug platform settings/simulator profiles; release uses platform trust stores and no badCertificateCallback or cleartext exception.

## Public contracts and boundaries

### Secure storage abstraction

The abstraction exposes only get/create install UUID, get/set region preference, get/set/clear pending receipt, and get/set/clear accepted receipt. It has no generic “write arbitrary sensitive string” API used by feature code. Storage failures disable submission with a safe error rather than falling back to unencrypted preferences.

### API methods

- getRegions() → catalog version + sorted countries; resolveRegion(latitude, longitude) → coarse region/catalog version; createSession(installUuid) → memory-only token/expiry/week; submit(request) → accepted receipt; getReceipt(uuid) → accepted/week only. Request/response schemas and errors are exactly spec 004.
- Connect timeout 5 seconds; region/request timeout 10 seconds; submission timeout 15 seconds. Only idempotent submission retries reuse the same UUID and byte-equivalent normalized payload. Session/region GETs may retry safely; location resolution is not automatically retried in the background.
- The client performs the same NFC, CRLF/CR→LF, trim, 1–2,000-code-point, and control-character validation as the server. It does not scrub or alter substantive text locally.

### Write states

Editing → Confirming → Submitting → Accepted. Editing may transition to Offline, ValidationError, or LocationRequired. Submitting may transition to StatusUnknown, WeeklyLimited, Accepted, or safe Error. StatusUnknown offers Retry (same UUID/payload) and Check status; it never silently creates a new UUID. Accepted is terminal for that UTC week and offers Pulse only.

## Behavioral invariants and state transitions

1. **First launch:** show privacy/region onboarding before Write. The user explicitly chooses approximate location or manual country. No OS permission prompt appears at launch without a preceding in-app rationale and action.
2. **Approximate location:** after rationale, request only when-in-use/coarse permission and one reduced-accuracy/balanced-power fix with a 10-second timeout. iOS declares NSLocationWhenInUseUsageDescription; Android declares ACCESS_COARSE_LOCATION only—never ACCESS_FINE_LOCATION or background location. Send coordinates once over HTTPS to /v1/regions/resolve, retain only region/catalog version, and release coordinate references immediately.
3. **Denial/failure:** denied/restricted permission, timeout, offline resolution, ambiguous/outside result, or resolver error leads to the manual country list with the message “No problem—choose your country manually. Approximate location is optional.” No precise-location fallback or settings deep-link loop is required.
4. **Manual catalog:** the bundled catalog supports offline selection. When online, refresh /v1/regions; a stale submission catalog triggers refresh and safe retry only after receipt status is known. Catalog generation is deterministic and CI-compared with the API source.
5. **Region change:** settings requires explicit confirmation: “Changing country affects future reflections only. Your weekly one-submission limit stays the same.” It never moves an accepted reflection or resets install identity. Re-resolution occurs only after a new explicit user action.
6. **Draft lifecycle:** text remains in memory while editing/backgrounded and is deliberately lost on process death. A visible notice says “Drafts stay in memory and disappear when Agora closes.” No local draft recovery is offered because it would violate the storage contract.
7. **Submission attempt:** validate → ensure region → generate UUIDv4 → persist pending_receipt → ensure unexpired memory session (create once if needed) → show confirmation → submit with duplicate taps disabled. Confirmation states the UTC week and “This cannot be edited or deleted.”
8. **Definitive success:** 200/201 or receipt=accepted clears pending/draft/session-sensitive controllers, stores accepted_receipt, and shows “Reflection received for the week of …”. It explains that the reflection appears only in aggregate snapshots when privacy thresholds are met.
9. **Uncertain failure:** timeout, connection loss, or 5xx preserves the in-memory draft and pending UUID and shows “We couldn’t confirm whether Agora received your reflection. Retry or check status before writing a new one.” Retry uses the identical UUID/payload; Check status calls the receipt endpoint.
10. **Receipt reconciliation:** accepted clears the draft and shows Accepted; not-found clears pending and permits editing/a fresh UUID; inconclusive network failure remains StatusUnknown. A 409 or 429 also triggers receipt reconciliation before telling the user to create another reflection.
11. **Definitive validation/auth errors:** 400 returns to editing with a safe field message and clears pending; 401 refreshes the session once and retries the same request; stale catalog refreshes the catalog. Release certificate errors never trigger an insecure retry.
12. **Weekly accepted state:** on restart, accepted_receipt with the current UTC week disables a second Write and offers Pulse. At Monday 00:00 UTC it returns to Editing. Local state is only a convenience; the server remains authoritative after reinstall/storage loss.
13. **Sensitive UI:** no reflection/coordinate/token appears in semantics labels, analytics, screenshots intended for docs, logs, or error reports. App-switcher shielding and FLAG_SECURE do not replace secure storage rules.

## UX and interaction nuances

### Agora Field Notes tokens

- **Light:** background #F7F3EA; surface #FFFDF8; primary text #17242B; muted text #5D6A70; civic teal #0F6B5C; amber #D88A2D (decorative/large warnings only); error #A43B3B; border #D8D2C4.
- **Dark:** background #111A1D; surface #182428; primary text #F2EEE5; muted text #A8B4B8; civic teal #63C5B2; amber #E5AA5B; error #F0A3A3; border #334248.
- Text contrast must be ≥4.5:1 and large text/icons/focus indicators ≥3:1 in every pairing used. Color never solely communicates error, sentiment, or state.
- Source Serif 4 display: 32/40, 24/32, and 20/28 styles. Inter body: 16/24, caption 14/20, and medium 16/20 button label. Support platform text scaling to at least 200% without clipped content or lost actions; use scrolling rather than truncating privacy text.
- Flat paper cards use 16dp radius, 1dp border, and zero elevation; buttons use 12dp radius. Page margins 24dp, spacing grid 16dp, maximum content width 600dp, minimum touch target 48dp, safe-area support, visible focus, logical semantics/focus order, and reduced-motion behavior. Standard transitions are 160 ms; disable nonessential animation when requested.

### Screens

- **Onboarding:** a quiet Field Notes welcome, three plain-language privacy facts (no public individual feed, memory-only drafts, coarse country + 30-day scrubbed retention), and two equal-prominence choices: Use approximate location / Choose country manually.
- **Write:** custom bottom tab labeled Write; one multiline field with no social chrome; coarse country and UTC week context; character counter appears only in the final 100 code points; persistent memory/privacy notice; one primary “Review reflection” button. Confirmation is a bottom sheet with finality/week/region and explicit Submit reflection action.
- **Submitting:** deterministic progress indicator and disabled duplicate action; no fake AI progress. Offline and StatusUnknown retain the draft and provide accessible Retry/Check status actions.
- **Accepted:** a simple paper receipt with week and Pulse action, no public link, share sheet, or individual permalink.
- **Settings:** region/change action, privacy/retention explanation, approximate-location re-resolve action, and links to public privacy/security docs. No advertising/analytics toggles because those SDKs are absent.
- Loading skeletons, validation, offline, unknown, weekly-limit, accepted, and error states have distinct text/icon treatment and meet screen-reader/focus requirements.

## Non-functional requirements and security

- Thin client: no model/runtime weights, federated learning, local database of reflections, or provider credentials. Only the public API base URL is configured.
- Secure storage/backup rules, no sensitive logs, no release TLS bypass, no cleartext, no third-party location/analytics SDK, and explicit permission declarations are release-checklist items.
- Use synthetic integration fixtures; docs screenshots contain invented text only. Third-party fonts/catalog assets require license/provenance checks.
- Performance target: interactive validation locally under 16 ms per typical keystroke on supported devices; network progress never blocks UI rendering. Accessibility and 200% text scaling are merge gates, not polish.
- Residual risks: third-party keyboard behavior, OS screenshot/recent-app behavior outside app control, coarse-region misclassification, reinstall/Sybil bypass, and local accepted-receipt metadata being cleared. Document rather than overclaim.

## Approach and alternatives

Implement ADR 005 with explicit state machines and a narrow secure-storage port. Manual country uses a generated offline catalog; approximate location is a single explicit server resolution. Alternatives rejected: stock Material 3, persistent drafts for convenience, editable submissions with persisted credentials, automatic location on launch, fine/background location, or debug certificate bypass in release.

## Acceptance scenarios

- [ ] **Happy path / manual Write:** given a new install and manually selected country, when the user enters valid synthetic text and confirms, then one accepted receipt is stored, draft/session memory is cleared, and no raw text appears in persistent storage/logs.
- [ ] **Happy path / approximate location:** given explicit rationale and coarse permission, when one synthetic fix resolves, then only country/catalog version persists and manifest/plist contain no fine/background permission.
- [ ] **Edge / denial and offline:** given denied/restricted permission, timeout, ambiguous result, or offline resolution, when onboarding continues, then manual country selection remains available with the specified message.
- [ ] **Edge / storage inspection:** given editing, backgrounding, submission, and process death, when platform storage/backup/logs are inspected, then only the four allowlisted non-content values exist and drafts/tokens/coordinates do not survive.
- [ ] **Failure / uncertain submission:** given a timeout after the server accepts, when the user retries or checks status, then the same UUID reconciles to Accepted without a duplicate or a request to retype the reflection.
- [ ] **Failure / process death:** given process death before a definitive response, when the app restarts with only pending_receipt, then receipt lookup determines Accepted versus fresh Editing without recovering or persisting draft text.
- [ ] **Edge / weekly and region change:** given an accepted current-week receipt, when the user changes country or reaches Monday 00:00 UTC, then the old reflection is not moved, no second current-week submission is allowed, and the new week resets only the Write state.
- [ ] **Failure / auth/catalog/TLS:** given expired session, stale catalog, or untrusted certificate, when submission runs, then one safe session/catalog recovery occurs where allowed and TLS failure never falls back to cleartext or trust-all behavior.
- [ ] **Edge / accessibility:** given light/dark, 200% text scaling, screen reader, reduced motion, and small-screen fixtures, when widget/golden/semantics tests run, then contrast, focus, labels, touch targets, and all actions meet the tokens without clipping.
- [ ] **Failure / secure storage:** given Keychain/Keystore read or write failure, when onboarding/submission is attempted, then a safe error is shown and no unencrypted fallback write occurs.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| Visual system | Custom Agora Field Notes tokens and Source Serif 4/Inter OFL fonts | confirmed for this draft |
| Persistent local values | Install UUID, coarse region/version, pending UUID, accepted UUID/week only | confirmed |
| Location | Explicit one-time coarse fix + offline manual catalog; no fine/background permission | confirmed |
| Draft recovery | None; pending receipt reconciles acceptance without content recovery | confirmed |
| Submission mutation | None after acceptance | confirmed |
| Development TLS | Debug platform trust only; release system trust with no bypass | confirmed |

No blocking questions remain.

## Subtasks

Deferred to /plan. Expected order: design tokens/secure-storage port; generated region catalog and onboarding; memory session/API client; Write state machine/confirmation; pending/accepted receipt recovery; platform permissions/TLS; accessibility, integration, and real-device verification.

## Test plan

- **Unit / integration (engineer):** normalization parity fixtures, state-transition tests, storage allowlist/backup configuration checks, API error mapping, idempotent retry payload equality, catalog generation equality, permission delegation, and token/draft memory lifecycle.
- **Black-box contract (qa):** run the app against spec 004 HTTPS contract fixtures and inspect network payloads, persistent app data, logs, and backup exclusions without reading implementation internals.
- **Mobile E2E (qa):** Android/iOS integration tests for manual/approximate onboarding, grant/deny, offline, timeout, process death, receipt recovery, weekly limit, region change, and accepted state. Add real-device Keychain/Keystore, app-switcher, keyboard, permission, and trusted-certificate smoke checks before release.
- **Visual/accessibility (qa):** golden tests for every token/state at light/dark and 200% text scale; automated contrast calculation; semantics/focus/touch-target checks; reduced-motion verification.
- **Commands after implementation (from mobile/):** flutter analyze; dart format --output=none --set-exit-if-changed .; flutter test; flutter test integration_test with documented Android/iOS devices. No verification is claimed during authoring.

## Documentation impact

Update README Flutter setup/emulator/real-device/TLS instructions, docs/privacy.md local-storage/location/retention table, docs/api.md client error handling, font/catalog licenses, and permission-string rationale. Keep public screenshots synthetic and document residual keyboard/Sybil/location risks.

## Rollout and rollback

Enable onboarding/Write only after spec 004 contract tests pass in closed synthetic testing. Request location only after privacy review of exact platform strings. Roll back by disabling Write/location resolution in the client while preserving the install UUID and accepted/pending receipt metadata; never “fix” rollback by clearing identity or exporting drafts. Storage-key changes require an explicit secure migration so upgrades do not accidentally create a new weekly identity.
