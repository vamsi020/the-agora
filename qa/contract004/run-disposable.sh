#!/usr/bin/env bash
set -euo pipefail

# Synthetic, disposable Compose runner. It uses non-default host ports so it
# can coexist with a developer stack, runs the public schema contract, and
# deliberately never invokes a down migration or touches unrelated projects.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
project="agora-contract004-$$"
export COMPOSE_PROJECT_NAME="$project"
export POSTGRES_PASSWORD="qa-local-postgres-only"
export AGORA_MIGRATION_DB_PASSWORD="qa-local-migration-only"
export AGORA_API_DB_PASSWORD="qa-local-api-only"
export AGORA_WORKER_DB_PASSWORD="qa-local-worker-only"
export AGORA_MIGRATION_DB_DSN="postgres://agora_migration:${AGORA_MIGRATION_DB_PASSWORD}@db:5432/agora?sslmode=disable"
export AGORA_API_DB_DSN="postgres://agora_api:${AGORA_API_DB_PASSWORD}@db:5432/agora?sslmode=disable"
export AGORA_WORKER_DB_DSN="postgres://agora_worker:${AGORA_WORKER_DB_PASSWORD}@db:5432/agora?sslmode=disable"
export AGORA_PAYLOAD_HMAC_SECRET="qa-synthetic-payload-secret-at-least-32-bytes"
export AGORA_AI_BASE_URL="https://api.example.invalid/v1"
export AGORA_AI_API_KEY="qa-invalid-provider-key"
export AGORA_AI_MODEL="qa-synthetic-model"
export AGORA_HTTPS_HOST_PORT="${AGORA_HTTPS_HOST_PORT:-18443}"
export AGORA_POSTGRES_HOST_PORT="${AGORA_POSTGRES_HOST_PORT:-15432}"
export AGORA_TLS_CERT_SOURCE="$root/dev-certs/localhost.crt"
export AGORA_TLS_KEY_SOURCE="$root/dev-certs/localhost.key"
export AGORA_TLS_CA_SOURCE="$root/dev-certs/localhost.crt"
export AGORA_CONTRACT_BASE_URL="https://localhost:${AGORA_HTTPS_HOST_PORT}"
export AGORA_CONTRACT_CA_FILE="$root/dev-certs/localhost.crt"
export AGORA_CONTRACT_ADMIN_DSN="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:${AGORA_POSTGRES_HOST_PORT}/agora?sslmode=disable"
export AGORA_CONTRACT_RUN_LIMITS="${AGORA_CONTRACT_RUN_LIMITS:-0}"

cleanup() {
  (cd "$root" && docker compose down >/dev/null 2>&1) || true
}
trap cleanup EXIT

cd "$root"
if [[ ! -f migrations/000002_unlimited_submissions.up.sql ]]; then
  echo "BLOCKED: issue #4 migration 000002 is absent from this worktree" >&2
  exit 3
fi
if [[ ! -f dev-certs/localhost.crt || ! -f dev-certs/localhost.key ]]; then
  echo "missing local TLS fixture; generate dev-certs/localhost.crt and .key per README (never commit)" >&2
  exit 2
fi

docker compose config --quiet
docker compose up --build --detach --wait db migrate api

# Run the non-mutating public and DB-observable contracts first.
run_limits="${AGORA_CONTRACT_RUN_LIMITS:-0}"
AGORA_CONTRACT_RUN_LIMITS=0 go test -tags=contract004 ./qa/contract004 -count=1 -v
if [[ "$run_limits" == "1" ]]; then
  for endpoint in sessions resolve submissions receipts; do
    docker compose restart api
    for _ in $(seq 1 30); do
      if go test -tags=contract004 ./qa/contract004 -run '^TestContractCommonHealthAndNotFound$' -count=1 >/dev/null 2>&1; then
        break
      fi
      sleep 1
    done
    AGORA_CONTRACT_RUN_LIMITS=1 AGORA_CONTRACT_LIMIT_ENDPOINT="$endpoint" \
      go test -tags=contract004 ./qa/contract004 -run '^TestContractRateLimitsIgnoreSpoofedForwardingHeaders$' -count=1 -v
  done
fi

docker compose stop db
for _ in $(seq 1 20); do
  status=$(curl --silent --output /tmp/opencode/contract004-storage.out --write-out '%{http_code}' \
    --cacert "$AGORA_CONTRACT_CA_FILE" -H 'Content-Type: application/json' \
    --request POST "$AGORA_CONTRACT_BASE_URL/v1/sessions" || true)
  if [[ "$status" == "503" ]]; then
    grep -q 'STORAGE_UNAVAILABLE' /tmp/opencode/contract004-storage.out
    break
  fi
  sleep 1
done
if [[ "${status:-}" != "503" ]]; then
  echo "storage outage returned ${status:-no-response}, want 503 STORAGE_UNAVAILABLE" >&2
  exit 1
fi
docker compose start db
for _ in $(seq 1 30); do
  if docker compose exec -T db pg_isready -U postgres -d agora >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker compose restart api
for _ in $(seq 1 30); do
  if curl --silent --fail --cacert "$AGORA_CONTRACT_CA_FILE" "$AGORA_CONTRACT_BASE_URL/v1/health" >/dev/null; then
    break
  fi
  sleep 1
done

AGORA_CONTRACT_RUN_LOAD=1 go test -tags=contract004 ./qa/contract004 -run '^TestContractLoadP95$' -count=1 -v

docker compose logs --no-color api >"$root/.contract004-api.log"
if grep -Eq 'qa\.person@example\.invalid|555-010-0199|qa\.example\.invalid|192\.0\.2\.77|60\.0000,-160\.0000|query-secret|Synthetic contact' "$root/.contract004-api.log"; then
  echo 'contract log leak canary detected' >&2
  exit 1
fi
