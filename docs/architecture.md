# Architecture

## Current implementation

- `cmd/migrate`: embedded versioned migrations and explicit confirmed down operations.
- `cmd/api`: HTTPS-only lifecycle and isolated database/HMAC/TLS configuration; spec-004 product routes are integrated in later work.
- `cmd/worker`: worker configuration and scheduler liveness marker; provider logic is integrated in later work.
- `mobile/`: Flutter privacy onboarding, Write, settings, exact spec-004 client contracts, and native coarse-location/secure-storage/screen-protection adapters.


- `cmd/migrate`: embedded versioned migrations, `up`, `version`, and explicit confirmed `down` operations.
- `cmd/api`: HTTPS-only process on port 8443; validates API database, payload-HMAC, and TLS configuration, composes all issue-4 region/session/submission/receipt routes, and runs expired-session cleanup.
- `cmd/worker`: validates worker database and AI configuration, initializes a minute-0 UTC scheduler liveness marker, and does not map or call a provider.

The initial migration creates isolated `self` and `town` schemas, the migration ledger, exact 003-b tables/constraints/indexes, and least-privilege runtime roles. Migration 000002 implements ADR 009 by removing `self.weekly_rate_limits` and the session pseudonym/week columns. API issue-4 routes are implemented; provider logic and pulse aggregation remain outside issue 4.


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
loopback :${AGORA_POSTGRES_HOST_PORT:-5432} -> db -> agora_backend
loopback :${AGORA_HTTPS_HOST_PORT:-8443} -> api -> agora_backend
                    worker -> agora_backend + agora_egress
                    migrate -> agora_backend
```


`db` persists data in the `agora-db` named volume. `migrate` depends on PostgreSQL health and must complete successfully before `api` or `worker` starts. The backend network is internal. The API has no egress network; the worker is the only service attached to the egress network.

## Configuration boundary

Compose passes only named environment variables to each service. It does not pass the entire `.env` file. API and worker receive disjoint credentials: the API receives no AI credentials, and the worker receives no TLS private key or payload HMAC secret. There is no install HMAC secret or install identity contract.

## Region and request flow

The shared source under `regions/` is pinned to Natural Earth 1:50m Admin-0 Countries 5.1.1 (SHA-256 `5fed4333…b853139`) plus a reviewed ISO 3166-1 alpha-2 crosswalk. Its geometry stays server-only; a deterministic generator produces the server embed and a mobile code/name projection. See [`regions/README.md`](../regions/README.md). Resolution is offline and distinguishes one mapping (region), zero mappings (manual fallback), and ambiguous/disputed/overlapping mappings (manual fallback).

In-memory request protection keys only on the TCP peer from `RemoteAddr`; `X-Forwarded-For` is ignored. Sessions use 20 accepted creations per 15 minutes, resolution 30 completed resolver attempts per hour, submissions 30 accepted/conflicted attempts per minute, and receipts 60 requests per minute. Validation happens before reservation, and a resolver reservation is released if admission or resolution fails/cancels; completed 200/404/409 outcomes consume capacity. Buckets and the resolver semaphore are bounded and reset on process restart; an occupied resolver permit set immediately fails the request with 503 rather than queueing it. Shared NAT/container/proxy peers share a bucket; this is an availability guard rather than a per-person or weekly quota, and raw peers are never logged or persisted. The scrubber crosses a one-shot OS process boundary with length-prefixed byte limits of `4*MaxInputCodePoints` and `4*MaxOutputCodePoints`; the P2 child is killed on timeout and never receives network or database access.

The API owns expired-session deletion (startup plus hourly), while the worker owns the inclusive 30-day submission purge on its hourly scheduler. Each path selects only its table, is idempotent, and cannot cascade into Town; failures are safe-code alerts followed by retry on the next run.

## Privacy boundary

Raw reflection text, precise coordinates, IP addresses, and session tokens must remain out of persistence and logs. PostgreSQL enforces separate `self` and `town` schemas: API credentials can read/insert/delete anonymous sessions and read/insert submissions, cannot write Town or read aggregation runs, and worker credentials cannot access sessions, TLS keys, or the payload HMAC secret. Town aggregates contain no source UUID or cross-schema reference.

