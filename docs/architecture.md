# Architecture foundation

## Current implementation scope

The repository establishes the Go module and container entry-point/build contracts for:

- `cmd/migrate`: embedded versioned migrations, `up`, `version`, and explicit confirmed `down` operations.
- `cmd/api`: HTTPS-only process on port 8443; validates API database, HMAC, payload-HMAC, and TLS configuration, and exposes `GET /v1/health`.
- `cmd/worker`: validates worker database and AI configuration, initializes a minute-0 UTC scheduler liveness marker, and does not map or call a provider.

The initial migration creates isolated `self` and `town` schemas, the migration ledger, exact 003-b tables/constraints/indexes, and least-privilege runtime roles. The API health route and worker scheduler marker are lifecycle primitives only; product HTTP endpoints and provider logic remain out of scope.

## Compose topology

```text
loopback :5432 -> db -> agora_backend
loopback :8443 -> api -> agora_backend
                    worker -> agora_backend + agora_egress
                    migrate -> agora_backend
```

`db` persists data in the `agora-db` named volume. `migrate` depends on PostgreSQL health and must complete successfully before `api` or `worker` starts. The backend network is internal. The API has no egress network; the worker is the only service attached to the egress network.

## Configuration boundary

Compose passes only named environment variables to each service. It does not pass the entire `.env` file. API and worker receive disjoint credentials: the API receives no AI credentials, and the worker receives no TLS private key or install/payload HMAC secret.

## Privacy boundary

Raw reflection text, precise coordinates, IP addresses, and session tokens must remain out of persistence and logs. PostgreSQL enforces separate `self` and `town` schemas: API credentials cannot write Town or read aggregation runs, and worker credentials cannot access sessions, weekly allowances, TLS keys, or install/payload HMAC secrets. Town aggregates contain no source UUID or cross-schema reference.
