# the-agora

## Foundation quickstart

This checkout provides the 003-a through 003-c container/module foundation: isolated PostgreSQL schemas, HTTPS API health, worker scheduler liveness, and persistence transaction primitives. Product submission/Pulse routes and a real LLM provider are implemented by later specs.

1. Copy a local environment file and set the required development values:

   ```sh
   cp .env.example .env
   ```

2. Build and validate the Compose stack:

   ```sh
   docker compose config --quiet
   docker compose build
   ```

3. If runtime validation is available:

   ```sh
   docker compose up --build --detach --wait
   docker compose ps
   docker compose down
   ```

PostgreSQL publishes only `127.0.0.1:5432`; the API HTTPS health server publishes only `127.0.0.1:8443`. The worker has no published host port. 003-b creates the `self` and `town` schemas, the migration ledger, runtime roles, exact tables, constraints, and least-privilege grants. Restarting does not remove the `agora-db` volume; do not use `docker compose down -v`.

The API HTTPS healthcheck uses `/healthcheck` inside the scratch runtime and validates `AGORA_TLS_CA_FILE` (default `/run/config/dev-ca.crt`); mount the development CA there. The healthcheck does not disable certificate verification.

## Migration operations

`migrate up` is the only automatic Compose operation. `migrate version` reports applied versions. Down migrations are destructive and deliberately manual; run them explicitly only after review:

```sh
docker compose run --rm migrate down -confirm 1
```

The command requires a second typed `down 1` confirmation. The migration performs its down SQL and ledger deletion in one transaction. Compose startup never invokes down. `docker compose down` (without `-v`) preserves `agora-db`; volume deletion is a separate destructive operation.

## Development commands

```sh
go mod tidy
gofmt -w cmd/api/main.go cmd/migrate/main.go cmd/worker/main.go cmd/healthcheck/main.go internal/db/transaction_test.go internal/town/town_test.go internal/retention/retention_test.go
go test ./...
```

Live PostgreSQL transaction, Town publication, and retention tests require `AGORA_TEST_DATABASE_URL`. They do not start containers automatically. Ordinary unit runs skip these integration tests unless an explicit database URL is provided. Operators should use a disposable PostgreSQL database or ephemeral container and never use `down -v` for normal verification.

## Architecture boundary

- `db` is isolated on the internal backend network and uses a persistent named volume.
- `migrate` runs once, after PostgreSQL health, and is the only Compose service with migration credentials.
- `api` is on the backend network only and is given API database, HMAC, and TLS configuration.
- `worker` is on the backend and external egress networks and is given worker database and AI provider configuration only.
- The runtime containers are non-root, read-only, and drop all Linux capabilities.

Raw reflections, precise coordinates, IP addresses, and session tokens must never be persisted or logged. Production secrets are supplied through individual environment variables, never by forwarding an entire environment file.
