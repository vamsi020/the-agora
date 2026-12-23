# Agora

Agora is an open-source, privacy-first civic reflection application. Citizens may submit unlimited free-text reflections per UTC week and receive macro-level community pulse snapshots. Individual reflections are not published in a public feed.

## Project status

The MVP specifications are approved and implementation is in progress. Issue #3 provides the Compose, PostgreSQL, migration, health, and persistence foundation. Issue #4 adds the region/session/scrubbing contracts and privacy-first transactional submission API; Pulse and a real LLM provider remain owned by later specs.

## Quickstart

### Prerequisites

- Go 1.26.12 or the version in `go.mod`
- Docker or Podman with Docker Compose compatibility
- OpenSSL for local development certificates
- Flutter 3.38.5 / Dart 3.10.4 for CI parity; Flutter 3.50.4 is also checked for forward compatibility

1. Copy the environment template:

   ```sh
   cp .env.example .env
   ```

2. Fill local-only secrets in `.env`. Never commit it.

3. Generate a local development certificate and key:

   ```sh
   mkdir -p dev-certs
   openssl req -x509 -newkey rsa:2048 -nodes -days 30 \
     -keyout dev-certs/localhost.key -out dev-certs/localhost.crt \
     -subj '/CN=localhost' \
     -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1' \
     -addext 'basicConstraints=critical,CA:TRUE' \
     -addext 'keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign'
   chmod 0755 dev-certs
   chmod 0644 dev-certs/localhost.key dev-certs/localhost.crt
   ```

4. Validate and build the Compose stack:

   ```sh
   docker compose config --quiet
   docker compose build
   docker compose up --build --detach --wait
   docker compose ps
   docker compose down
   ```

PostgreSQL publishes only loopback (default `127.0.0.1:5432`); the API HTTPS server publishes only loopback (default `127.0.0.1:8443`). Override the bind ports with `AGORA_POSTGRES_HOST_PORT` and `AGORA_HTTPS_HOST_PORT` for isolated tests or a simultaneous local stack. The worker has no published host port. Restarting does not remove `agora-db`; `docker compose down -v` is destructive and excluded from normal rollback.

The API healthcheck verifies `AGORA_TLS_CA_FILE` at `/run/config/dev-ca.crt` and does not disable certificate verification. Mount development certificates only from `dev-certs/`.

## Migration operations

`migrate up` is the only automatic Compose operation. `migrate version` reports applied versions. Down migrations are destructive and deliberately manual:

```sh
 docker compose run --rm migrate down -confirm 1
```

The command requires a second typed `down 1` confirmation. Compose startup never invokes down.

## Development commands

```sh
go mod tidy
gofmt -w cmd/api/main.go cmd/migrate/main.go cmd/worker/main.go cmd/healthcheck/main.go internal/db/transaction_test.go internal/town/town_test.go internal/retention/retention_test.go
go test ./...
go test -race ./...
go vet ./...
go run ./cmd/regions && git diff --exit-code -- internal/region/catalog.gen.json mobile/assets/regions/regions.json
docker compose config --quiet
docker compose build
git diff --check
./qa/contract004/run-disposable.sh
```

Live PostgreSQL migration, Town publication, and retention tests require a disposable database with roles bootstrapped by `docker/db/00-roles.sh`, migrations applied, and `AGORA_TEST_DATABASE_URL`, `AGORA_MIGRATION_DB_DSN`, `AGORA_API_DB_DSN`, and `AGORA_WORKER_DB_DSN` exported. Run them with `go test -p 1 ./...` so packages do not share schema state concurrently. They do not start containers automatically. Ordinary unit runs skip integration tests unless an explicit database URL is provided. `qa/contract004/run-disposable.sh` uses only synthetic credentials and a uniquely named Compose project, non-default loopback ports, and disposable TLS to verify the public HTTPS/schema contract. Set `AGORA_CONTRACT_RUN_LIMITS=1` only when running rate-limit checks against that fresh project.

## Flutter onboarding

The Flutter client implements rationale-first region onboarding, a memory-only Write/confirmation flow, immutable same-payload retry, receipt recovery, and confirmed settings actions. Manual country selection works from the bundled geometry-free catalog. Only country/catalog version and a pending receipt UUID are persisted in platform secure storage—never drafts, coordinates, sessions, or search text.

Uncertain submissions retry the exact UUID and bytes. A stale-catalog response first reconciles the receipt; only confirmed 404 permits a refreshed catalog and a new UUID. See `docs/api.md` for the complete client retry contract.

See `mobile/README.md` for setup, emulator/device commands, CI-native golden policy, unavailable-runtime notes, and release gates. The current synthetic region catalog and platform fallback fonts are intentional development limitations; canonical catalog generation and reviewed font assets are required before public release.

## Architecture and privacy

- Architecture: `docs/architecture.md`
- Privacy and data handling: `docs/privacy.md`
- API: `docs/api.md`
- AI evaluation: `docs/ai-evaluation.md`

The `db` service is on the internal backend network and uses a persistent named volume. `migrate` receives migration credentials only. `api` receives API database, payload-HMAC, and TLS configuration but no AI credentials. `worker` receives worker database and AI configuration but no TLS or payload HMAC secret. There is no install HMAC secret or install identity.

Raw reflections, precise coordinates, IP addresses, and session tokens must never be persisted or logged. Region source/provenance is documented in `regions/README.md`; frozen issue-4 request and error contracts are in `docs/api.md`, with synthetic vectors under `testdata/fixtures/`.

## Contributing and security

Read `CONTRIBUTING.md`. Report vulnerabilities through `.github/SECURITY.md`. Fill `.github/pull_request_template.md` for every PR. Review `docs/repository-settings.md` before public release.

## License

Apache-2.0. Third-party provenance is in `docs/third-party.md`; legal review remains a public-release gate.
