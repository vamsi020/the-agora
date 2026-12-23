# Issue #4 black-box contract suite

> Deferred from pull-request CI: the disposable runner depends on Docker-published
> host ports, which are not reliable on GitHub-hosted runners. Run it manually in
> a Docker-capable local environment. Normal Go, race, PostgreSQL, formatting,
> Flutter, secret, and vulnerability checks remain pull-request gates.

This is an independent, API-only suite for spec 004. It imports no application packages and owns no implementation fixtures. It exercises HTTPS externally; the optional database checks use the documented PostgreSQL schema/role contract only.

## UX / browser

N/A: spec 004 is API-only. Browser/mobile permission rationale, Write, pointer/keyboard interaction, offline state, and process-death messaging are owned by spec 005.

## Run after issue #4 is implemented

Exact repository verification commands:

```sh
go test ./...
go test -race ./...
go vet ./...
docker compose config --quiet
```

Run the disposable-Compose HTTPS suite with a fresh stack. Use synthetic local credentials/certificates only; never commit `.env` or private keys.

```sh
AGORA_CONTRACT_RUN_LIMITS=1 ./qa/contract004/run-disposable.sh
```

The runner builds and starts the public Compose contract, waits for health, and runs:

```sh
go test -tags=contract004 ./qa/contract004 -count=1 -v
```

Required environment for external/manual execution:

- `AGORA_CONTRACT_BASE_URL=https://localhost:18443` (the disposable runner default)
- `AGORA_CONTRACT_CA_FILE=/path/to/dev-ca.crt`
- `AGORA_CONTRACT_ADMIN_DSN=...` (required for schema checks; the runner supplies it)
- `AGORA_CONTRACT_RUN_LIMITS=1` only against a fresh disposable stack because limits share the TCP peer bucket

When `dev-certs/localhost.crt` and `.key` are absent, the runner requires `openssl` and generates a short-lived self-signed certificate in a single temporary scratch directory. It is marked `CA:TRUE`, has digital-signature, key-encipherment, and certificate-signing key usages, and contains `DNS:localhost` plus `IP:127.0.0.1` SANs. The scratch directory and files are readable by container UID 65532. Certificate files, request bodies, and captured logs are removed by the runner's guarded exit trap and are never added to the repository.

The runner supplies `AGORA_POSTGRES_HOST_PORT=15432` and `AGORA_HTTPS_HOST_PORT=18443` by default so it can coexist with the normal local stack. It runs database schema/lifecycle assertions through the documented PostgreSQL contract and never imports application packages. With `AGORA_CONTRACT_RUN_LIMITS=1`, it restarts the API before each session/resolve/submission/receipt threshold so TCP-peer buckets are isolated. It also stops PostgreSQL to verify a safe 503, recovers the stack, measures synthetic catalog p95 latency, and scans captured API logs for canaries.

## Current activation state

The suite runs against the implemented issue #4 routes and migration. It skips only when run outside the disposable runner without `AGORA_CONTRACT_BASE_URL`, or skips database assertions when no admin DSN is supplied. QA remains implementation-independent and imports no application packages.

## Safety

- Synthetic values only; no real reflections, identities, coordinates, production DSNs, or credentials.
- The runner uses a unique Compose project and named-volume cleanup. It does not invoke migration down commands and does not remove unrelated volumes.
- HTTPS certificate verification remains enabled (TLS 1.2+).
- Logs should be captured and manually scanned for the test canaries. The suite also ensures response bodies/headers do not echo them.

## External-only limitations

Injected scrubber timeouts, occupied-resolver saturation, every disputed/antimeridian geometry fixture, and accelerated pre/post-Monday clocks are deterministic engine/unit checks. They intentionally are not exposed as production test endpoints. `CHECKLIST.md` identifies those cases as **Unit**; all externally observable acceptance behavior is run by the disposable script.
