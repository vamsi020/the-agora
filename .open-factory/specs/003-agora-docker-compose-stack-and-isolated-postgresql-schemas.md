---
id: 003-agora-docker-compose-stack-and-isolated-postgresql-schemas
title: Agora Docker Compose stack and isolated PostgreSQL schemas
status: done
issue: 3
created: 2026-12-22T23:48:58.803Z
updated: 2026-12-23T09:04:09.080Z
---

# Agora Docker Compose stack and isolated PostgreSQL schemas

## Problem

Agora needs an identical, auditable local/deployment topology and a technical Self/Town boundary before any product endpoint or worker is implemented. A single database user or shared schema would make the privacy architecture merely conventional rather than enforceable.

## Goals

- Provide Compose services db, migrate, api, and worker with health/dependency ordering, persistent PostgreSQL storage, non-root runtime containers, and no unnecessary exposed ports.
- Create versioned self and town schemas with exact constraints, indexes, retention hooks, and no cross-schema foreign keys.
- Enforce least-privilege runtime roles and network/secret boundaries: API cannot write Town or call the LLM; worker cannot create submissions/sessions or access TLS/install-HMAC secrets.
- Make clean-checkout startup and non-destructive restart/rollback repeatable with synthetic development data only.

## Non-goals

- Product endpoint handlers, Flutter UI, PII recognizer logic, or LLM prompt/provider implementation beyond configuration contracts.
- Kubernetes, serverless, managed-cloud-specific resources, PostgreSQL public exposure, or automatic destructive down migrations.
- Backups or replication in MVP; these require a separate retention/encryption design and must not become hidden copies of Self data.
- Real user/citizen seed data.

## Data model and storage contract

### Files and services

- **compose.yaml** — services db, migrate, api, worker; volume agora-db; networks agora_backend (internal) and agora_egress (worker only).
- **docker/Dockerfile** — multi-stage, pinned Go builder and minimal non-root runtime targets api, worker, migrate. Runtime images contain only their required binary, CA certificates, timezone data, and explicitly mounted configuration.
- **cmd/migrate/main.go** — embedded, versioned SQL migrations; migrate up is the only automatic Compose operation.
- **migrations/000001_initial_schema.up.sql** and matching down SQL — schema/role grants and tables below. Down migrations are manual, reviewed, and never run by Compose startup or rollback automation.
- **docker/db/00-roles.sh** — first-initialization role bootstrap using separate admin/API/worker passwords; later role changes use migrations, not editable init scripts alone.
- **docker/api and docker/worker healthcheck scripts** — no sensitive request data in health checks.

### Compose contract

- **db:** pinned PostgreSQL 16 image by immutable digest; POSTGRES_DB=agora; persistent agora-db at /var/lib/postgresql/data; host binding 127.0.0.1:5432:5432 only; pg_isready health check; attached only to agora_backend.
- **migrate:** same repository build, target migrate; receives only migration DB credentials; depends on db healthy; restart: no; exits nonzero on failure; api/worker require service_completed_successfully.
- **api:** non-root/read-only root filesystem, cap_drop ALL, no-new-privileges, temporary writable /tmp; HTTPS port 8443 with default host binding 127.0.0.1:8443:8443; health check GET /v1/health using the development CA; attached only to agora_backend. It receives API DB, TLS, HMAC, and payload-HMAC configuration, never AI credentials.
- **worker:** non-root/read-only with cap_drop ALL and no host ports; attached to agora_backend and agora_egress so only it can reach the configured LLM provider; receives worker DB and AI configuration, never TLS private keys or install/payload HMAC secrets. Scheduler default is minute 0 of every UTC hour.
- Compose maps individual environment variables per service; it must not pass the entire .env file to every container. Real-device LAN binding is an explicit developer override with firewall/TLS instructions, never the default.
- **Configuration names:** POSTGRES_PASSWORD (admin/migration), AGORA_API_DB_PASSWORD, AGORA_WORKER_DB_PASSWORD, AGORA_API_DB_DSN, AGORA_WORKER_DB_DSN, AGORA_MIGRATION_DB_DSN, AGORA_HMAC_SECRET, AGORA_PAYLOAD_HMAC_SECRET, AGORA_TLS_CERT_FILE, AGORA_TLS_KEY_FILE, AGORA_AI_BASE_URL, AGORA_AI_API_KEY, AGORA_AI_MODEL, AGORA_AI_CONTEXT_TOKENS, AGORA_AI_DAILY_INPUT_TOKEN_BUDGET, and AGORA_AI_DAILY_OUTPUT_TOKEN_BUDGET. DSNs may be assembled from separate passwords; passwords and DSNs must not be duplicated inconsistently.

### Roles and privileges

- Migration/admin role owns schemas and runs migrations; it is not used by api or worker.
- **agora_api:** CONNECT; USAGE on self/town; SELECT and INSERT on self.submissions; SELECT/INSERT/DELETE on self.sessions and self.weekly_rate_limits for expiry; SELECT on town.weekly_snapshots and town.weekly_themes. No Town writes, no aggregation_runs access, no submission DELETE, no role creation.
- **agora_worker:** CONNECT; USAGE on self/town; column-limited SELECT on self.submissions (id, week_start, region_code, region_catalog_version, scrubbed_text, created_at, updated_at, last_aggregated_at, processing_state, retry_count, safe_error_code); column-limited UPDATE only on self.submissions (updated_at, last_aggregated_at, processing_state, retry_count, safe_error_code); SELECT/INSERT/UPDATE on self.aggregation_runs; DELETE on self.submissions only for the retention job; SELECT/INSERT/UPDATE/DELETE on Town snapshot/theme tables for atomic replacement. No payload_hmac SELECT, sessions, rate limits, submission INSERT, role creation, or API TLS/HMAC configuration.
- Revoke PUBLIC CREATE/USAGE defaults as applicable and grant only explicit table privileges. No runtime role may bypass RLS or assume the migration role. Dashboard handlers use Town SELECT only and never join Self.

### Initial tables

All timestamps are timestamptz except week_start/date fields. UUIDs are generated by the client/worker, not identity sequences.

- **self.submissions:** id uuid PRIMARY KEY; week_start date NOT NULL CHECK (isodow Monday); region_code char(2) NOT NULL CHECK uppercase A–Z; region_catalog_version integer NOT NULL positive; scrubbed_text text NOT NULL CHECK character length 1–8,000; payload_hmac bytea NOT NULL CHECK octet_length 32; created_at/updated_at timestamptz NOT NULL default now; last_aggregated_at timestamptz NULL; processing_state text NOT NULL CHECK accepted/aggregated/failed; retry_count integer NOT NULL default 0 CHECK >=0; safe_error_code text NULL with bounded length. Index (region_code, week_start, created_at) and (created_at) for worker/retention.
- **self.sessions:** token_hash bytea PRIMARY KEY CHECK octet_length 32; weekly_pseudonym bytea NOT NULL CHECK octet_length 32; week_start date NOT NULL Monday; expires_at/created_at timestamptz NOT NULL; CHECK expires_at > created_at. Index expires_at. No submission_id column or foreign key.
- **self.weekly_rate_limits:** weekly_pseudonym bytea NOT NULL CHECK octet_length 32; week_start date NOT NULL Monday; created_at timestamptz NOT NULL default now; PRIMARY KEY (weekly_pseudonym, week_start). Index created_at. No submission_id column or foreign key.
- **self.aggregation_runs:** id uuid PRIMARY KEY; region_code char(2); week_start date Monday; state text CHECK running/succeeded/failed; input_count integer >=0; output_theme_count integer >=0; safe_error_code bounded text NULL; started_at/finished_at timestamptz. Index (region_code, week_start, started_at descending). No prompt, provider response, alias, or submission ID columns.
- **town.weekly_snapshots:** region_code char(2); week_start date Monday; state text CHECK partial/final/suppressed_partial/suppressed_final; total_submissions integer >=0; region_sentiment_label text CHECK positive/negative/neutral/mixed; region_sentiment_score numeric CHECK -1 through +1; generated_at/input_through timestamptz; schema_version integer positive; PRIMARY KEY (region_code, week_start). Index (week_start, region_code).
- **town.weekly_themes:** region_code/week_start/theme_key; label text 1–60 characters; summary text 1–280 characters; submission_count integer >=0; sentiment_label same aggregate enum; sentiment_score numeric -1 through +1; volume_change_pct numeric NULL; generated_at timestamptz; PRIMARY KEY (region_code, week_start, theme_key); foreign key only to town.weekly_snapshots on the same aggregate key. theme_key matches lowercase lowercase/digit/hyphen pattern and is at most 64 characters. No Self reference or source-text column.
- Cross-schema foreign keys are prohibited. Suppression visibility is enforced by the Pulse API because internal suppression evaluation needs the total; public responses omit suppressed totals/themes.

## Public contracts and boundaries

- **Compose CLI:** docker compose up --build --detach --wait starts dependencies in order; docker compose ps exposes only db loopback and API HTTPS loopback by default; docker compose logs must not contain DSNs, passwords, tokens, reflections, or coordinates.
- **Migration CLI:** cmd/migrate supports up, version, and an explicit manually invoked down with confirmation/documentation. Compose runs only up. Migration failure prevents api/worker startup.
- **Health:** db readiness, migration successful completion, API HTTPS liveness/readiness, and worker scheduler liveness are distinct. Worker provider failure does not make the container unhealthy forever; consecutive failure metrics/logs use safe codes.
- **Runtime configuration:** missing/weak required secrets, invalid DSNs, invalid TLS files, or unauthorized schema privileges fail startup with a safe error. AI configuration is required only for worker, not API/db/migrate.
- No runtime service exposes a generic SQL endpoint, debug endpoint, provider proxy, or unauthenticated metrics containing sensitive labels.

## Behavioral invariants and state transitions

1. Fresh volume: db healthy → roles initialized → migrations succeed → api/worker start. Any failed step stops dependents and preserves the volume for diagnosis.
2. Existing volume: init scripts do not silently reinitialize; migrations apply only new versions and preserve data.
3. API compromise cannot insert Town aggregates, read aggregation runs, delete source submissions, or make an outbound provider request through its attached network.
4. Worker compromise cannot mint sessions, consume weekly allowances, insert raw submissions, or read TLS/install-HMAC secrets.
5. Current Town replacement occurs in one transaction; constraint or publication failure rolls back all snapshot/theme changes.
6. Retention DELETE is limited to self.submissions created_at older than 30 days and is idempotent. Town aggregates and unrelated Self rows remain.
7. docker compose restart/down without -v preserves agora-db. down -v, down migrations, and volume deletion are destructive, explicitly documented, and excluded from normal rollback.
8. Schema changes are expand/contract compatible with the previous api/worker during rolling rollback. Constraints that would invalidate existing rows require a reviewed data migration.

## UX and interaction nuances

N/A — no end-user UI. Developer UX requires clear service dependency errors, safe log messages, documented emulator host names, and a non-destructive reset command separate from any destructive volume-reset command.

## Non-functional requirements and security

- Pin base images by digest and Go dependencies by go.sum; scan images/dependencies in CI. Containers run as non-root with read-only filesystems and dropped capabilities.
- PostgreSQL uses SCRAM authentication and strong random passwords. DSNs use sslmode=require for non-local deployment; local container-network TLS requirements are documented rather than silently disabled in production.
- API/worker/database networks and credentials limit lateral movement. Worker egress is restricted to the configured provider where the deployment platform supports egress firewalling.
- Migrations and seeds never contain real secrets/personal data. Development seeds use clearly synthetic reflections and coordinates.
- Persistent volume permissions prevent non-database containers from mounting or reading PostgreSQL files directly.

## Approach and alternatives

Use one Compose topology, embedded Go migrations, separate runtime roles, and an internal backend network per ADR 001. Alternatives rejected: a single powerful runtime DB user, automatic down migrations, exposing PostgreSQL for convenience, passing all environment variables to all services, or adding Kubernetes/serverless for MVP.

## Acceptance scenarios

- [x] **Happy path:** given a clean checkout and synthetic local environment, when docker compose up --build --detach --wait runs, then db/migrate/api/worker reach their expected states, only documented loopback ports are published, and schema/version checks succeed.
- [x] **Edge / persistence case:** given accepted synthetic data, when containers restart or docker compose down (without -v) and up runs, then the volume and schema data remain and migrations do not duplicate rows.
- [x] **Failure / migration path:** given an intentionally invalid migration in a disposable test, when startup runs, then migrate exits nonzero, api/worker do not start, the error contains no credentials, and the volume remains available for recovery.
- [x] **Security / API boundary:** given only agora_api credentials and network, when tests attempt Town INSERT, submission DELETE, aggregation-run access, role escalation, or provider egress, then every operation is denied.
- [x] **Security / worker boundary:** given only agora_worker credentials/configuration, when tests attempt session/rate-limit access, submission INSERT, TLS/HMAC secret reads, or role escalation, then every operation is denied.
- [x] **Edge / schema isolation:** given information_schema and pg_constraint inspection, when validation runs, then no Town→Self foreign key, source UUID/alias/coordinate/identity column, or PUBLIC write privilege exists.
- [x] **Failure / atomic publication:** given a transaction that inserts a valid snapshot and invalid theme, when commit is attempted, then neither row persists and the prior snapshot remains unchanged.
- [x] **Edge / retention boundary:** given synthetic rows at 29 and 30 days plus Town aggregates, when retention runs twice, then only eligible Self rows are deleted once and Town remains unchanged.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| PostgreSQL version | PostgreSQL 16 pinned by digest | confirmed for this draft |
| Migration mechanism | Embedded Go migrations via cmd/migrate; up only in Compose | confirmed for this draft |
| Runtime credentials | Separate admin, API, and worker passwords/DSNs | confirmed |
| Network | Internal backend; worker-only egress; loopback host ports by default | confirmed |
| Backups | Out of MVP; require separate encrypted retention design | confirmed |

No blocking questions remain.

## Subtasks

1. **[ ] 003-f1 — Freeze migration/bootstrap credential and ledger contracts**
   - **Scope:** Align the dedicated `agora_migration` role, password, DSN, bootstrap grants, private ledger schema, atomic migration/ledger transaction, and PostgreSQL 16 digest provenance. Reconcile all role and DSN names before further schema work.
   - **Touchpoints:** compose.yaml, .env.example, docker/db/00-roles.sh, migrations/000001_initial_schema.up.sql, migrations/000001_initial_schema.down.sql, cmd/migrate/main.go, cmd/migrate/main_test.go, migrations/README.md.
   - **Depends on:** Completed 003-a/003-b/003-c baseline.
   - **Review checkpoint:** `yes (contract/schema freeze, migration credentials, ledger atomicity, and permissions)`
   - **Done check:** Unit: `gofmt -w ... && go test ./... && go test -race ./...`. Black-box: disposable PostgreSQL clean volume proves migration/API/worker connectivity, rerun idempotence, private ledger, and migration-ledger rollback. Browser/UI: N/A—no UI.

2. **[ ] 003-f2 — Tighten schema, Town replacement, and worker/retention state**
   - **Scope:** Tighten exact NOT NULL/enum/nullability constraints from the spec; make Town replacement delete stale themes and snapshot/themes commit atomically; improve worker liveness age/refresh behavior; replace retention boundary tests with fixed timestamps and verify Town/unrelated Self rows remain.
   - **Touchpoints:** migrations/000001_initial_schema.up.sql, internal/town/town.go, internal/town/town_test.go, cmd/worker/main.go, cmd/worker/main_test.go, docker/worker/healthcheck.sh, internal/retention/retention.go, internal/retention/retention_test.go.
   - **Depends on:** 003-f1 approval.
   - **Review checkpoint:** `yes (stateful workflow, atomic publication, retention, and worker scheduler lifecycle)`
   - **Done check:** Unit/race plus live opt-in PostgreSQL tests prove stale-theme deletion, invalid-theme rollback, 29/30-day fixed retention boundaries, idempotence, and Town preservation. Black-box: PostgreSQL catalog/constraint assertions and external role probes. Browser/UI: N/A.

3. **[ ] 003-f3 — Prove startup, network, rollback, and role boundaries**
   - **Scope:** Verify clean/restart/failed-migration startup and migration-failure dependency halt; verify API/worker role denials, egress limitations, loopback ports, role escalation denial, PostgreSQL 16 digest provenance, API HTTP timeouts, and bootstrap/role-change behavior.
   - **Touchpoints:** compose.yaml, docker/Dockerfile, docker/db/00-roles.sh, cmd/api/main.go, cmd/worker/main.go, docs, README, migrations tests.
   - **Depends on:** 003-f2 approval.
   - **Review checkpoint:** `yes (network, permission, destructive lifecycle, and startup/rollback boundary)`
   - **Done check:** Unit/race: `go test -race ./...`. Black-box: disposable database/Compose startup, restart, failed-migration, role matrix, public ACL/schema isolation, port/network, and safe-log checks. No `down -v` except explicitly disposable test setup. Browser/UI: N/A.

4. **[ ] 003-d — Correct operational docs and close P2/P3 drift**
   - **Scope:** Update README, architecture/privacy docs, emulator networking, reset/rollback guidance, migration documentation, repository settings secrets, and stale architecture text. Keep docs aligned with implemented—not planned—behavior.
   - **Touchpoints:** README.md, docs/architecture.md, docs/privacy.md, docs/repository-settings.md, migrations/README.md, .env.example.
   - **Depends on:** 003-f3 approval.
   - **Review checkpoint:** `batch-to-final`
   - **Done check:** Documentation links/commands validate; README and architecture/privacy docs match Compose/schema/role behavior; no stale “003-b not implemented” or false auto-container claim. Unit/black-box/browser/UI: N/A beyond final integrated verification.

5. **[ ] 003-pr — Integrated QA and mandatory full branch convergence**
   - **Scope:** Run integrated unit/race, synthetic PostgreSQL/QA black-box, Compose/build/config, secret/format checks, and mandatory Tier 2 full reviewer across origin/main...HEAD. Resolve remaining P0/P1 via Prior Blockers Verification, then mark spec done and prepare PR delivery.
   - **Touchpoints:** full diff, GitHub Actions, issue #3, README/docs/spec status.
   - **Depends on:** 003-d.
   - **Review checkpoint:** `yes (mandatory full pre-PR branch convergence)`
   - **Done check:** `git diff --check`; `go test ./...`; `go test -race ./...`; `docker compose config --quiet`; `docker compose build`; actionlint; black-box role/migration/retention/publication checks; reviewer full approve; then push and `gh pr create` with `Closes #3`. Browser/UI: N/A.

## Test plan

- **Unit / integration (engineer):** migration up/version repeatability, constraint boundaries, role privilege matrices, network reachability, transaction rollback, retention boundaries, and configuration validation. Use disposable PostgreSQL volumes explicitly created by tests.
- **Black-box contract (qa):** inspect compose config, published ports, container users/capabilities, environment separation, health/dependency behavior, and safe logs from outside the implementation.
- **Browser / E2E:** N/A — no UI. API/mobile E2E in later specs uses the HTTPS endpoint and trusted development certificate.
- **Commands after implementation:** docker compose config --quiet; docker compose build; docker compose up --build --detach --wait; docker compose ps; go test ./...; go test -race ./...; SQL privilege/isolation integration suite; docker compose down (without -v). Never use down -v except in an explicitly disposable test environment. No verification is claimed during authoring.

## Documentation impact

Update README quickstart/troubleshooting, .env.example, docs/architecture.md with service/network/data-flow diagrams, docs/privacy.md with role/retention boundaries, docs/repository-settings.md for deployment secrets, and migration/dataset documentation. Document emulator host networking and real-device opt-in separately.

## Rollout and rollback

Apply additive migrations before deploying compatible api/worker images. Verify role grants and a synthetic end-to-end submission in closed testing before enabling real data. Roll back application images within the expand/contract window; disable worker before API rollback if publication semantics changed. Never use volume deletion or automatic down migrations as rollback. Backup/replication and production managed-database migration require separate ADRs and privacy review.
