# Agora client boundaries

This document records contract invariants for the current mobile checkpoint and later feature subtasks.

- Persistent storage exposes exactly the coarse `region_preference` and non-content `pending_receipt` recovery keys. Dart feature code has no arbitrary-key or arbitrary-sensitive-value API.
- `AgoraMethodChannelSecureStorage` is the only production secure-storage implementation. Android stores versioned AES-256-GCM envelopes in `agora_secure` SharedPreferences; the AES key is generated and retained by non-exportable Android Keystore. iOS stores UTF-8 values as `AfterFirstUnlockThisDeviceOnly`, non-synchronizing Keychain items. Platform errors fail closed and never trigger plaintext preferences.
- `AgoraMethodChannelLocation` exposes one explicit coarse fix. The Dart rationale is the only permission trigger. Android requests `ACCESS_COARSE_LOCATION` through the Activity, bridges exactly one permission result, and then starts at most one foreground provider update; iOS requests when-in-use authorization through the one-shot Core Location adapter. Permission UI and location resolution share a 10-second total deadline. Denial, timeout, interruption, missing providers, and other failures complete once with stable safe errors so callers can offer manual country selection; coordinates remain request-scoped. Activity destruction and provider cancellation release all pending native references without background or repeated permission requests.
- Screen protection is explicit per sensitive surface. Android applies `FLAG_SECURE`; iOS installs a neutral app-switcher shield while inactive. These controls do not protect reflection text from logs, third-party keyboards, or every OS/vendor capture path.
- Android `agora_secure.xml` is excluded from full backup, cloud backup, and device transfer. iOS Keychain items are this-device-only and not synchronizable, but platform backup behavior remains subject to OS implementation and must be real-device verified.
- The immutable submission snapshot is the retry payload source after confirmation. Never reconstruct it from mutable editor state after an uncertain outcome.
- Anonymous session responses and bearer tokens are memory-only.
- Coordinates are request-scoped inputs to the region resolver and must not be copied into state, logs, semantics, or persistence.
- The app rejects insecure API origins at configuration construction. Debug CA trust is platform-local; release trust remains with the OS.
- Fakes are test doubles only and model typed behavior, not platform security guarantees. Onboarding and the memory-only Write controller/screen are implemented. Process-restart receipt recovery, accepted-receipt persistence, and Settings remain later subtasks.
