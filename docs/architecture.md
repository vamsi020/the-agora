# Architecture

## Current implementation

- `cmd/migrate`: embedded versioned migrations and explicit confirmed down operations.
- `cmd/api`: HTTPS-only lifecycle and isolated database/HMAC/TLS configuration; spec-004 product routes are integrated in later work.
- `cmd/worker`: worker configuration and scheduler liveness marker; provider logic is integrated in later work.
- `mobile/`: Flutter privacy onboarding, Write, settings, exact spec-004 client contracts, and native coarse-location/secure-storage/screen-protection adapters.

## Mobile boundaries

```text
Onboarding/Settings -> typed controllers -> region/location/storage ports
Write -> WriteController -> frozen payload + memory session -> API client -> HTTPS
                              |                              |
                              v                              v
                       secure pending UUID              server receipt
```

The controller owns state transitions; it does not perform arbitrary secure-storage writes. `SecureStoragePort` allows only country/catalog and pending UUID operations. `AgoraSessionStore`, draft text, normalized snapshots, coordinates, and request-scoped token values are process memory only.

Submission is a two-phase contract. Confirmation freezes NFC-normalized UTF-8 bytes and a random UUID, then persists only the UUID before any network send. Ambiguous outcomes retry those exact bytes and UUID. A stale-catalog response must check the receipt first; only confirmed 404 permits a refreshed catalog and a new UUID. Receipt acceptance never recovers draft content after process death.

## Compose topology

```text
loopback :5432 -> db -> agora_backend
loopback :8443 -> api -> agora_backend
                    worker -> agora_backend + agora_egress
                    migrate -> agora_backend
```

`db` persists a named volume. `migrate` completes before `api` or `worker`. The backend network is internal; the API has no egress network and the worker alone joins egress. API and worker receive disjoint credentials.

## Privacy boundary

Raw reflection text, precise coordinates, IP addresses, and session tokens must remain out of persistence and logs. PostgreSQL separates `self` and `town`: API credentials cannot write Town or read aggregation runs, and worker credentials cannot access sessions, weekly allowances, TLS keys, or HMAC secrets. Town aggregates contain no source UUID or cross-schema reference.

The Flutter client keeps only coarse region metadata and a pending receipt UUID in platform secure storage. Release TLS uses platform roots. No client-side model, local reflection database, analytics SDK, precise/background location permission, or debug certificate bypass exists.
